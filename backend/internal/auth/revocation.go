package auth

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klinux/velero-dashboard/internal/session"
	"go.uber.org/zap"
)

// RevocationRefresh is how often the revocation list is re-read from the
// store (and failed writes retried), so a logout on one replica reaches the
// others within this delay.
const RevocationRefresh = 15 * time.Second

// Revocations answers "is this session revoked?" from an in-memory copy of
// the persisted revocation list, so checking it on every request costs no I/O.
//
// The list only grows until entries expire, so the local copy is always the
// union of what this replica revoked and what it read from the store: a slow
// or stale read can never undo a revocation. Revocations that could not be
// written are kept as pending and written again on every refresh.
//
// Until the list has been read once, nothing is known about what was revoked,
// so Ready reports false and sessions are refused (see Sessions). After that,
// a failed refresh keeps the last known list.
type Revocations struct {
	store  session.Store
	logger *zap.Logger
	loaded atomic.Bool

	mu           sync.RWMutex
	state        session.State // everything known to be revoked
	pending      session.State // revoked here but not yet persisted
	pendingEpoch uint64        // bumped whenever pending grows
}

// NewRevocations loads the revocation list and, while ctx is alive, keeps it
// in sync with the store. If the first read fails it is retried quickly
// (1s, doubling up to RevocationRefresh) until it succeeds.
func NewRevocations(ctx context.Context, store session.Store, logger *zap.Logger) *Revocations {
	r := &Revocations{store: store, logger: logger}
	r.refresh(ctx)
	go func() {
		retry := time.Second
		for {
			wait := RevocationRefresh
			if !r.Ready() {
				wait = retry
				retry = min(retry*2, RevocationRefresh)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
				r.refresh(ctx)
			}
		}
	}()
	return r
}

// Ready reports whether the revocation list has been read from the store at
// least once. Before that, no session can be trusted.
func (r *Revocations) Ready() bool { return r.loaded.Load() }

func (r *Revocations) refresh(ctx context.Context) {
	r.flushPending(ctx)

	st, err := r.store.Load(ctx)
	if err != nil {
		if r.Ready() {
			// Keep the last known list rather than forgetting revocations.
			r.logger.Warn("Failed to load session revocation list; keeping the last one", zap.Error(err))
		} else {
			r.logger.Error("Failed to load session revocation list; sessions are refused until it loads", zap.Error(err))
		}
		return
	}
	r.mu.Lock()
	st.Merge(r.state)
	st.Prune(time.Now())
	r.state = st
	// st is now shared: revocations may change it as soon as the lock is
	// released, so read what the log needs first.
	sessionCount, userCount := len(st.Sessions), len(st.Users)
	r.mu.Unlock()
	if !r.loaded.Swap(true) {
		r.logger.Info("Session revocation list loaded", zap.Int("sessions", sessionCount), zap.Int("users", userCount))
	}
}

// flushPending retries writing revocations whose first write failed.
func (r *Revocations) flushPending(ctx context.Context) {
	r.mu.RLock()
	if r.pending.Empty() {
		r.mu.RUnlock()
		return
	}
	pending, epoch := r.pending.Clone(), r.pendingEpoch
	r.mu.RUnlock()

	if err := r.store.Update(ctx, func(st *session.State) {
		st.Merge(pending)
		st.Prune(time.Now())
	}); err != nil {
		r.logger.Warn("Failed to persist pending session revocations; will retry", zap.Error(err))
		return
	}
	r.mu.Lock()
	if r.pendingEpoch == epoch {
		r.pending = session.State{}
	}
	r.mu.Unlock()
}

// IsRevoked reports whether the session described by claims was revoked.
func (r *Revocations) IsRevoked(c *Claims) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, ok := r.state.Sessions[c.ID]; ok {
		return true
	}
	var issued time.Time
	if c.IssuedAt != nil {
		issued = c.IssuedAt.Time
	}
	if !r.state.All.IsZero() && issued.Before(r.state.All) {
		return true
	}
	for _, key := range userKeys(c) {
		if before, ok := r.state.Users[key]; ok && issued.Before(before) {
			return true
		}
	}
	return false
}

// Users are revoked by their stable subject (the OIDC iss+sub, or the Basic
// username) or by display name. Display names can repeat between people, so
// revoking by name may sign out more than one person, never fewer.
func subjectKey(subject string) string { return "sub:" + subject }
func usernameKey(name string) string   { return "name:" + name }

func userKeys(c *Claims) []string {
	keys := []string{usernameKey(c.Username)}
	if c.Subject != "" {
		keys = append(keys, subjectKey(c.Subject))
	}
	return keys
}

// RevokeSession revokes one session until its token would have expired.
func (r *Revocations) RevokeSession(ctx context.Context, id string, expires time.Time) error {
	return r.update(ctx, func(st *session.State) { st.Sessions[id] = expires })
}

// RevokeSubject revokes every current session of the user with this subject.
func (r *Revocations) RevokeSubject(ctx context.Context, subject string) error {
	cutoff := revocationCutoff()
	return r.update(ctx, func(st *session.State) { st.Users[subjectKey(subject)] = cutoff })
}

// RevokeUser revokes every current session whose username is name.
func (r *Revocations) RevokeUser(ctx context.Context, name string) error {
	cutoff := revocationCutoff()
	return r.update(ctx, func(st *session.State) { st.Users[usernameKey(name)] = cutoff })
}

// RevokeAll revokes every current session of every user.
func (r *Revocations) RevokeAll(ctx context.Context) error {
	cutoff := revocationCutoff()
	return r.update(ctx, func(st *session.State) { st.All = cutoff })
}

// revocationCutoff rounds up to the next second: JWT iat has one-second
// precision, so a session issued in the same second as the revocation
// must count as revoked too. A login in that second has to be repeated.
func revocationCutoff() time.Time {
	return time.Now().Truncate(time.Second).Add(time.Second)
}

// update records a revocation locally right away, then persists it. If the
// write fails the revocation stays enforced here and is retried on refresh.
func (r *Revocations) update(ctx context.Context, mutate func(*session.State)) error {
	delta := session.State{}.Clone() // initialised maps
	mutate(&delta)

	r.mu.Lock()
	r.state.Merge(delta)
	r.mu.Unlock()

	err := r.store.Update(ctx, func(st *session.State) {
		st.Merge(delta)
		st.Prune(time.Now())
	})
	if err != nil {
		r.mu.Lock()
		r.pending.Merge(delta)
		r.pendingEpoch++
		r.mu.Unlock()
	}
	return err
}

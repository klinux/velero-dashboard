package auth

import (
	"context"
	"sync"
	"time"

	"github.com/klinux/velero-dashboard/internal/session"
	"go.uber.org/zap"
)

// RevocationRefresh is how often the revocation list is re-read from the
// store, so a logout on one replica reaches the others within this delay.
const RevocationRefresh = 15 * time.Second

// Revocations answers "is this session revoked?" from an in-memory copy of
// the persisted revocation list, so checking it on every request costs no I/O.
type Revocations struct {
	store  session.Store
	logger *zap.Logger

	mu    sync.RWMutex
	state session.State
}

// NewRevocations loads the revocation list and, while ctx is alive, keeps it
// in sync with the store.
func NewRevocations(ctx context.Context, store session.Store, logger *zap.Logger) *Revocations {
	r := &Revocations{store: store, logger: logger}
	r.refresh(ctx)
	go func() {
		t := time.NewTicker(RevocationRefresh)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				r.refresh(ctx)
			}
		}
	}()
	return r
}

func (r *Revocations) refresh(ctx context.Context) {
	st, err := r.store.Load(ctx)
	if err != nil {
		// Keep the last known list rather than forgetting revocations.
		r.logger.Warn("Failed to load session revocation list", zap.Error(err))
		return
	}
	r.mu.Lock()
	r.state = st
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
	if before, ok := r.state.Users[c.Username]; ok && issued.Before(before) {
		return true
	}
	return false
}

// RevokeSession revokes one session until its token would have expired.
func (r *Revocations) RevokeSession(ctx context.Context, id string, expires time.Time) error {
	return r.update(ctx, func(st *session.State) { st.Sessions[id] = expires })
}

// RevokeUser revokes every current session of username.
func (r *Revocations) RevokeUser(ctx context.Context, username string) error {
	cutoff := revocationCutoff()
	return r.update(ctx, func(st *session.State) { st.Users[username] = cutoff })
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

func (r *Revocations) update(ctx context.Context, mutate func(*session.State)) error {
	var saved session.State
	err := r.store.Update(ctx, func(st *session.State) {
		mutate(st)
		st.Prune(time.Now())
		saved = *st
	})

	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil {
		r.state = saved
		return nil
	}
	// The store write failed: still enforce the revocation on this replica.
	local := r.state
	copyState := session.State{All: local.All, Sessions: map[string]time.Time{}, Users: map[string]time.Time{}}
	for k, v := range local.Sessions {
		copyState.Sessions[k] = v
	}
	for k, v := range local.Users {
		copyState.Users[k] = v
	}
	mutate(&copyState)
	r.state = copyState
	return err
}

package auth

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/klinux/velero-dashboard/internal/session"
	"go.uber.org/zap"
)

// outageStore fails reads and/or writes while the flags are set. The flags
// are atomic because the refresh goroutine reads them.
type outageStore struct {
	*session.MemoryStore
	failLoad, failUpdate atomic.Bool
}

func (s *outageStore) Load(ctx context.Context) (session.State, error) {
	if s.failLoad.Load() {
		return session.State{}, errors.New("simulated store unavailable")
	}
	return s.MemoryStore.Load(ctx)
}

func (s *outageStore) Update(ctx context.Context, mutate func(*session.State)) error {
	if s.failUpdate.Load() {
		return errors.New("simulated write failure")
	}
	return s.MemoryStore.Update(ctx, mutate)
}

func testSession(id string) *Claims {
	c := &Claims{}
	c.ID = id
	c.IssuedAt = jwt.NewNumericDate(time.Now())
	return c
}

func TestSessionsAreRefusedUntilTheRevocationListLoads(t *testing.T) {
	store := &outageStore{MemoryStore: session.NewMemoryStore()}
	store.failLoad.Store(true)
	env := newTestEnvWith(t, store)
	if env.sessions.Ready() {
		t.Fatal("sessions must not be ready before the revocation list was read")
	}

	// A session token that would otherwise be valid.
	token, _, err := env.jwt.GenerateSession(UserInfo{Username: "alice", Role: RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	status, body := env.do(t, "GET", "/api/thing", nil, map[string]string{"Authorization": "Bearer " + token})
	if status != 503 || !strings.Contains(body, CodeSessionsUnavailable) {
		t.Errorf("request while unavailable: got %d %s, want 503 %s", status, body, CodeSessionsUnavailable)
	}
	if status, _, cookies := env.apiToken(t, "alice", "pw"); status != 503 || len(cookies) != 0 {
		t.Errorf("API token while unavailable: got %d with %d cookies, want 503 and none", status, len(cookies))
	}
	status, body = loginStatus(t, env, "alice")
	if status != 503 || !strings.Contains(body, CodeSessionsUnavailable) {
		t.Errorf("login while unavailable: got %d %s, want 503", status, body)
	}

	// Once the store answers, even with an empty list, sessions work.
	store.failLoad.Store(false)
	env.sessions.revocations.refresh(t.Context())
	if !env.sessions.Ready() {
		t.Fatal("a successful read, even of an empty list, must make sessions ready")
	}
	if status, _ := env.do(t, "GET", "/api/thing", nil, map[string]string{"Authorization": "Bearer " + token}); status != 200 {
		t.Errorf("after load: got %d, want 200", status)
	}
	env.login(t, "alice")
}

func TestFirstLoadIsRetriedInTheBackground(t *testing.T) {
	store := &outageStore{MemoryStore: session.NewMemoryStore()}
	store.failLoad.Store(true)
	r := NewRevocations(t.Context(), store, zap.NewNop())
	if r.Ready() {
		t.Fatal("ready before any successful read")
	}
	store.failLoad.Store(false)
	deadline := time.Now().Add(5 * time.Second)
	for !r.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("the first read was not retried within 5s")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestLaterLoadFailuresKeepTheLastList(t *testing.T) {
	store := &outageStore{MemoryStore: session.NewMemoryStore()}
	r := NewRevocations(t.Context(), store, zap.NewNop())
	if err := r.RevokeSession(t.Context(), "sid", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	store.failLoad.Store(true)
	r.refresh(t.Context())
	if !r.Ready() {
		t.Error("a failed refresh after the first load must not make sessions unavailable")
	}
	if !r.IsRevoked(claimsAt("sid", "alice", time.Now())) {
		t.Error("a failed refresh forgot a revocation")
	}
}

func TestLogoutReportsAPendingRevocationWithACode(t *testing.T) {
	store := &outageStore{MemoryStore: session.NewMemoryStore()}
	env := newTestEnvWith(t, store)
	l := env.login(t, "alice")
	store.failUpdate.Store(true)
	status, body := env.do(t, "POST", "/api/auth/logout", l.cookie, map[string]string{CSRFHeader: l.csrfToken})
	if status != 503 || !strings.Contains(body, `"code":"`+CodeRevocationPending+`"`) {
		t.Fatalf("got %d %s, want 503 with code %s", status, body, CodeRevocationPending)
	}
	if status, _ := env.do(t, "GET", "/api/thing", l.cookie, nil); status != 401 {
		t.Errorf("session still usable on this replica after a pending logout: %d", status)
	}
}

func loginStatus(t *testing.T, env *testEnv, user string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"username":"`+user+`","password":"pw"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := env.app.Test(req, testTimeoutMs)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// Revocations arriving right as the first load succeeds must not race with
// it (run with -race).
func TestRevocationsDuringFirstLoadDontRace(t *testing.T) {
	store := &outageStore{MemoryStore: session.NewMemoryStore()}
	store.failLoad.Store(true)
	r := NewRevocations(t.Context(), store, zap.NewNop())
	store.failLoad.Store(false)
	deadline := time.Now().Add(5 * time.Second)
	for !r.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("the first read was not retried within 5s")
		}
		runtime.Gosched()
	}
	if err := r.RevokeSession(t.Context(), "existing", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := r.RevokeSubject(t.Context(), "alice"); err != nil {
		t.Fatal(err)
	}
}

// Open WebSockets are re-checked with SessionActive: it must turn false when
// the session is revoked or expires.
func TestSessionActive(t *testing.T) {
	env := newTestEnv(t)
	live := claimsAt("live", "alice", time.Now())
	live.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
	if !env.sessions.SessionActive(live) {
		t.Fatal("a valid session should be active")
	}
	expired := claimsAt("old", "alice", time.Now().Add(-2*time.Hour))
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Second))
	if env.sessions.SessionActive(expired) {
		t.Error("an expired session should not be active")
	}
	if err := env.sessions.revocations.RevokeSession(t.Context(), "live", live.ExpiresAt.Time); err != nil {
		t.Fatal(err)
	}
	if env.sessions.SessionActive(live) {
		t.Error("a revoked session should not be active")
	}
}

func TestAdminRevocationReportsAPendingWriteWithACode(t *testing.T) {
	store := &outageStore{MemoryStore: session.NewMemoryStore()}
	env := newTestEnvWith(t, store)
	admin := env.login(t, "alice")
	bob := env.login(t, "bob")
	store.failUpdate.Store(true)

	req := httptest.NewRequest("POST", "/api/auth/sessions/revoke", strings.NewReader(`{"username":"bob"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(CSRFHeader, admin.csrfToken)
	req.AddCookie(admin.cookie)
	resp, err := env.app.Test(req, testTimeoutMs)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 503 || !strings.Contains(string(body), `"code":"`+CodeRevocationPending+`"`) {
		t.Fatalf("got %d %s, want 503 with code %s", resp.StatusCode, body, CodeRevocationPending)
	}
	if status, _ := env.do(t, "GET", "/api/thing", bob.cookie, nil); status != 401 {
		t.Errorf("bob's session still usable on this replica: %d", status)
	}
}

// The replica that accepted the revocation must clear the affected browser's
// cookie even if persistence is pending and other replicas still accept it.
func TestAdminRevocationClearsOnlyAffectedSessionCookie(t *testing.T) {
	for _, tc := range []struct {
		name, body    string
		pending, self bool
	}{
		{"everyone", `{"all":true}`, false, true},
		{"self by name", `{"username":"alice"}`, false, true},
		{"self by subject", `{"subject":"alice"}`, false, true},
		{"other user", `{"username":"bob"}`, false, false},
		{"everyone pending", `{"all":true}`, true, true},
		{"self pending", `{"subject":"alice"}`, true, true},
		{"other pending", `{"username":"bob"}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &outageStore{MemoryStore: session.NewMemoryStore()}
			env := newTestEnvWith(t, store)
			admin := env.login(t, "alice")
			store.failUpdate.Store(tc.pending)
			req := httptest.NewRequest("POST", "/api/auth/sessions/revoke", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(CSRFHeader, admin.csrfToken)
			req.AddCookie(admin.cookie)
			resp, err := env.app.Test(req, testTimeoutMs)
			if err != nil {
				t.Fatal(err)
			}
			want := 204
			if tc.pending {
				want = 503
			}
			if resp.StatusCode != want {
				t.Fatalf("got %d, want %d", resp.StatusCode, want)
			}
			cleared := false
			for _, cookie := range resp.Cookies() {
				if cookie.Name == SessionCookie {
					cleared = cookie.Value == "" && cookie.Expires.Before(time.Now()) && cookie.Path == "/"
				}
			}
			if cleared != tc.self {
				t.Errorf("session cookie cleared = %t, want %t", cleared, tc.self)
			}
			if signOut := resp.Header.Get("X-Session-Revoked") == "true"; signOut != tc.self {
				t.Errorf("caller notified of revocation = %t, want %t", signOut, tc.self)
			}
		})
	}
}

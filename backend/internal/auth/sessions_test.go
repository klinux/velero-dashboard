package auth

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/klinux/velero-dashboard/internal/session"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type testEnv struct {
	app      *fiber.App
	sessions *Sessions
	store    *session.MemoryStore
	jwt      *JWTManager
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	users := "alice:" + string(hash) + ":admin,bob:" + string(hash) + ":viewer"

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	store := session.NewMemoryStore()
	jwtMgr := NewJWTManager("test-secret", time.Hour)
	sessions := NewSessions(jwtMgr, NewRevocations(ctx, store, zap.NewNop()), "auto", "http://localhost:3000", zap.NewNop())
	provider, _ := NewBasicProvider(users, sessions, zap.NewNop())

	app := fiber.New()
	provider.SetupRoutes(app.Group("/api"))
	api := app.Group("/api", provider.Middleware())
	api.Get("/auth/me", sessions.Me)
	api.Post("/auth/logout", sessions.Logout)
	api.Get("/thing", func(c *fiber.Ctx) error { return c.SendString("read") })
	api.Post("/thing", func(c *fiber.Ctx) error { return c.SendString("written") })
	api.Post("/auth/sessions/revoke", RequireRole(RoleAdmin), sessions.RevokeSessions)
	return &testEnv{app: app, sessions: sessions, store: store, jwt: jwtMgr}
}

type loginResult struct {
	cookie    *http.Cookie
	csrfToken string
	token     string
}

func (e *testEnv) login(t *testing.T, user string) loginResult {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"username":"`+user+`","password":"pw"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.app.Test(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("login: %v %v", err, resp.StatusCode)
	}
	var body struct {
		CSRFToken string `json:"csrfToken"`
		Token     string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	for _, c := range resp.Cookies() {
		if c.Name == SessionCookie {
			return loginResult{cookie: c, csrfToken: body.CSRFToken, token: body.Token}
		}
	}
	t.Fatal("no session cookie set")
	return loginResult{}
}

func (e *testEnv) do(t *testing.T, method, path string, cookie *http.Cookie, headers map[string]string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestLoginSetsHttpOnlySessionCookie(t *testing.T) {
	e := newTestEnv(t)
	l := e.login(t, "alice")
	if !l.cookie.HttpOnly {
		t.Error("session cookie must be HttpOnly")
	}
	if l.cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax", l.cookie.SameSite)
	}
	if l.cookie.Path != "/" {
		t.Errorf("Path = %q, want /", l.cookie.Path)
	}
	if l.csrfToken == "" {
		t.Error("login must return the CSRF token")
	}

	code, body := e.do(t, "GET", "/api/auth/me", l.cookie, nil)
	if code != 200 || !strings.Contains(body, `"csrfToken":"`+l.csrfToken+`"`) || !strings.Contains(body, `"username":"alice"`) {
		t.Fatalf("me = %d %s", code, body)
	}
}

func TestCookieSessionRequiresCSRFTokenOnWrites(t *testing.T) {
	e := newTestEnv(t)
	l := e.login(t, "alice")

	if code, _ := e.do(t, "GET", "/api/thing", l.cookie, nil); code != 200 {
		t.Fatalf("GET with cookie = %d, want 200", code)
	}
	if code, _ := e.do(t, "POST", "/api/thing", l.cookie, nil); code != 403 {
		t.Fatalf("POST without CSRF token = %d, want 403", code)
	}
	if code, _ := e.do(t, "POST", "/api/thing", l.cookie, map[string]string{CSRFHeader: "nope"}); code != 403 {
		t.Fatalf("POST with wrong CSRF token = %d, want 403", code)
	}
	other := e.login(t, "bob")
	if code, _ := e.do(t, "POST", "/api/thing", l.cookie, map[string]string{CSRFHeader: other.csrfToken}); code != 403 {
		t.Fatalf("POST with another session's CSRF token = %d, want 403", code)
	}
	if code, body := e.do(t, "POST", "/api/thing", l.cookie, map[string]string{CSRFHeader: l.csrfToken}); code != 200 || body != "written" {
		t.Fatalf("POST with CSRF token = %d %s, want 200", code, body)
	}
}

func TestBearerClientsDoNotNeedCSRFToken(t *testing.T) {
	e := newTestEnv(t)
	l := e.login(t, "alice")
	code, _ := e.do(t, "POST", "/api/thing", nil, map[string]string{"Authorization": "Bearer " + l.token})
	if code != 200 {
		t.Fatalf("Bearer POST = %d, want 200", code)
	}
}

func TestUnauthenticatedAndLegacyTokensAreRejected(t *testing.T) {
	e := newTestEnv(t)
	if code, _ := e.do(t, "GET", "/api/thing", nil, nil); code != 401 {
		t.Fatalf("no credentials = %d, want 401", code)
	}

	// A token from before sessions existed has no ID and can't be revoked.
	legacy, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		Username:         "alice", Role: RoleAdmin,
	}).SignedString([]byte("test-secret"))
	if code, _ := e.do(t, "GET", "/api/thing", &http.Cookie{Name: SessionCookie, Value: legacy}, nil); code != 401 {
		t.Fatalf("legacy token = %d, want 401", code)
	}

	// WebSocket tickets are not sessions.
	ticket, _ := e.jwt.GenerateWSTicket(UserInfo{Username: "alice", Role: RoleAdmin}, "sid")
	if code, _ := e.do(t, "GET", "/api/thing", &http.Cookie{Name: SessionCookie, Value: ticket}, nil); code != 401 {
		t.Fatalf("ticket as session = %d, want 401", code)
	}
}

func TestLogoutRevokesTheSession(t *testing.T) {
	e := newTestEnv(t)
	l := e.login(t, "alice")
	keep := e.login(t, "alice") // another device

	code, _ := e.do(t, "POST", "/api/auth/logout", l.cookie, map[string]string{CSRFHeader: l.csrfToken})
	if code != 204 {
		t.Fatalf("logout = %d, want 204", code)
	}
	// Replaying the old cookie (or its token as Bearer) must fail.
	if code, _ := e.do(t, "GET", "/api/thing", l.cookie, nil); code != 401 {
		t.Fatalf("after logout, cookie = %d, want 401", code)
	}
	if code, _ := e.do(t, "GET", "/api/thing", nil, map[string]string{"Authorization": "Bearer " + l.token}); code != 401 {
		t.Fatalf("after logout, bearer = %d, want 401", code)
	}
	if code, _ := e.do(t, "GET", "/api/thing", keep.cookie, nil); code != 200 {
		t.Fatalf("other session = %d, want 200", code)
	}
}

func TestAdminCanRevokeAUsersSessions(t *testing.T) {
	e := newTestEnv(t)
	admin := e.login(t, "alice")
	bob := e.login(t, "bob")

	// A viewer can't revoke.
	code, _ := e.do(t, "POST", "/api/auth/sessions/revoke", bob.cookie, map[string]string{CSRFHeader: bob.csrfToken})
	if code != 403 {
		t.Fatalf("viewer revoke = %d, want 403", code)
	}

	req := httptest.NewRequest("POST", "/api/auth/sessions/revoke", strings.NewReader(`{"username":"bob"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: admin.cookie.Value})
	req.Header.Set(CSRFHeader, admin.csrfToken)
	resp, _ := e.app.Test(req)
	if resp.StatusCode != 204 {
		t.Fatalf("admin revoke = %d, want 204", resp.StatusCode)
	}

	if code, _ := e.do(t, "GET", "/api/thing", bob.cookie, nil); code != 401 {
		t.Fatalf("bob after revoke = %d, want 401", code)
	}
	if code, _ := e.do(t, "GET", "/api/thing", admin.cookie, nil); code != 200 {
		t.Fatalf("alice after revoking bob = %d, want 200", code)
	}
}

func claimsAt(id, user string, issued time.Time) *Claims {
	c := &Claims{Username: user}
	c.ID = id
	c.IssuedAt = jwt.NewNumericDate(issued)
	return c
}

func TestRevocationCutoffs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := NewRevocations(ctx, session.NewMemoryStore(), zap.NewNop())

	before := time.Now().Add(-time.Minute)
	if err := r.RevokeUser(ctx, "bob"); err != nil {
		t.Fatal(err)
	}
	after := time.Now().Add(2 * time.Second) // past the rounded-up cutoff

	if !r.IsRevoked(claimsAt("1", "bob", before)) {
		t.Error("bob's earlier session should be revoked")
	}
	if !r.IsRevoked(claimsAt("1b", "bob", time.Now())) {
		t.Error("a bob session from the same second should be revoked")
	}
	if r.IsRevoked(claimsAt("2", "bob", after)) {
		t.Error("bob's later session should be valid")
	}
	if r.IsRevoked(claimsAt("3", "alice", before)) {
		t.Error("alice should not be affected")
	}

	if err := r.RevokeAll(ctx); err != nil {
		t.Fatal(err)
	}
	if !r.IsRevoked(claimsAt("3", "alice", before)) {
		t.Error("revoke all should revoke alice")
	}
}

func TestRevocationsAreSharedThroughTheStore(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := session.NewMemoryStore()
	a := NewRevocations(ctx, store, zap.NewNop())
	b := NewRevocations(ctx, store, zap.NewNop()) // another replica

	c := claimsAt("sid-1", "alice", time.Now())
	if err := a.RevokeSession(ctx, "sid-1", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	b.refresh(ctx)
	if !b.IsRevoked(c) {
		t.Fatal("replica b should see the revocation after refresh")
	}

	// Expired entries are pruned on the next write.
	_ = a.RevokeSession(ctx, "old", time.Now().Add(-time.Minute))
	st, _ := store.Load(ctx)
	if _, ok := st.Sessions["old"]; ok {
		t.Error("expired revocations should be pruned")
	}
	if _, ok := st.Sessions["sid-1"]; !ok {
		t.Error("live revocation should be kept")
	}
}

func TestSecureCookieModes(t *testing.T) {
	cases := []struct {
		mode, frontend string
		want           bool
	}{
		{"auto", "http://localhost:3000", false},
		{"auto", "https://velero.example.com", true},
		{"true", "http://localhost:3000", true},
		{"false", "https://velero.example.com", false},
	}
	for _, tc := range cases {
		s := NewSessions(NewJWTManager("k", time.Hour), nil, tc.mode, tc.frontend, zap.NewNop())
		app := fiber.New()
		app.Get("/", func(c *fiber.Ctx) error {
			_, _, err := s.Start(c, UserInfo{Username: "a", Role: RoleViewer})
			return err
		})
		resp, _ := app.Test(httptest.NewRequest("GET", "/", nil))
		var secure bool
		for _, c := range resp.Cookies() {
			if c.Name == SessionCookie {
				secure = c.Secure
			}
		}
		if secure != tc.want {
			t.Errorf("mode=%s frontend=%s: Secure=%v, want %v", tc.mode, tc.frontend, secure, tc.want)
		}
	}
}

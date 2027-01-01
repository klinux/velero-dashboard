package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/klinux/velero-dashboard/internal/session"
)

func TestJWTRejectsOtherAlgorithms(t *testing.T) {
	m := NewJWTManager("secret", time.Hour)
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		Username:         "x",
		Role:             RoleAdmin,
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Validate(tok); err == nil {
		t.Fatal("HS512 token must be rejected, only HS256 is issued")
	}
}

func TestJWTRequiresExpiration(t *testing.T) {
	m := NewJWTManager("secret", time.Hour)
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{Username: "x", Role: RoleAdmin}).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Validate(tok); err == nil {
		t.Fatal("token without exp must be rejected")
	}
}

func TestWSTicketIsSeparateFromSessionToken(t *testing.T) {
	m := NewJWTManager("secret", time.Hour)
	user := UserInfo{Username: "alice", Role: RoleViewer}

	ticket, err := m.GenerateWSTicket(user, testSession("session-1"))
	if err != nil {
		t.Fatal(err)
	}
	if c, err := m.ValidateWSTicket(ticket); err != nil || c.Username != "alice" {
		t.Fatalf("ticket should be valid for /ws: %v", err)
	}
	if _, err := m.Validate(ticket); err == nil {
		t.Fatal("a WebSocket ticket must not be accepted as an API session token")
	}

	session, err := m.Generate(user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.ValidateWSTicket(session); err == nil {
		t.Fatal("a long-lived session token must not be accepted by /ws")
	}
}

func TestWSTicketExpiresQuickly(t *testing.T) {
	m := NewJWTManager("secret", time.Hour)
	ticket, _ := m.GenerateWSTicket(UserInfo{Username: "alice", Role: RoleViewer}, testSession("session-1"))
	c, err := m.ValidateWSTicket(ticket)
	if err != nil {
		t.Fatal(err)
	}
	if ttl := c.ExpiresAt.Sub(c.IssuedAt.Time); ttl > time.Minute {
		t.Fatalf("ticket lifetime %s is too long", ttl)
	}
}

func TestWSTicketCarriesItsSession(t *testing.T) {
	m := NewJWTManager("secret", time.Hour)
	start := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	sess := &Claims{Username: "Alice Display"}
	sess.ID = "session-1"
	sess.Subject = "https://idp.example#alice"
	sess.IssuedAt = jwt.NewNumericDate(start)

	raw, err := m.GenerateWSTicket(UserInfo{Username: "Alice Display", Subject: sess.Subject, Role: RoleViewer}, sess)
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := m.ValidateWSTicket(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ticket.IssuedAt.Before(start.Add(time.Minute)) {
		t.Error("the ticket's own iat should be when it was issued, not the session start")
	}
	owner := ticket.TicketSession()
	if owner == nil {
		t.Fatal("ticket doesn't name its session")
	}
	if owner.ID != sess.ID || owner.Subject != sess.Subject || owner.Username != sess.Username {
		t.Errorf("owner = %q/%q/%q, want the session's ID, subject and username", owner.ID, owner.Subject, owner.Username)
	}
	if !owner.IssuedAt.Equal(start) {
		t.Errorf("owner iat = %v, want the session start %v", owner.IssuedAt.Time, start)
	}

	// Revocation of the ticket matches revocation of its session: a subject
	// cutoff after the session started but before the ticket was issued.
	r := &Revocations{state: session.State{}.Clone()}
	r.state.Users[subjectKey(sess.Subject)] = start.Add(time.Minute)
	if !r.IsRevoked(sess) {
		t.Fatal("the session itself should be revoked")
	}
	if !r.IsRevoked(owner) {
		t.Error("the ticket of a revoked session must be revoked too")
	}
}

func TestWSTicketWithoutSessionIsRefused(t *testing.T) {
	m := NewJWTManager("secret", time.Hour)
	raw, _ := m.GenerateWSTicket(UserInfo{Username: "alice"}, nil)
	ticket, err := m.ValidateWSTicket(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ticket.TicketSession() != nil {
		t.Error("a ticket with no session must not yield an owner")
	}
}

func TestWSTicketNeverOutlivesItsSession(t *testing.T) {
	for _, ttl := range []time.Duration{5 * time.Second, time.Hour} {
		t.Run(ttl.String(), func(t *testing.T) {
			m := NewJWTManager("secret", ttl)
			user := UserInfo{Username: "alice", Role: RoleViewer}
			_, sess, err := m.GenerateSession(user)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := m.GenerateWSTicket(user, sess)
			if err != nil {
				t.Fatal(err)
			}
			ticket, err := m.ValidateWSTicket(raw)
			if err != nil {
				t.Fatal(err)
			}
			if over := ticket.ExpiresAt.Sub(sess.ExpiresAt.Time); over > 0 {
				t.Errorf("ticket expires %v after its session", over)
			}
			if ticket.ExpiresAt.Sub(ticket.IssuedAt.Time) > WSTicketTTL {
				t.Error("ticket lifetime exceeds WSTicketTTL")
			}
		})
	}
}

func TestWSTicketCarriesSessionExpiry(t *testing.T) {
	m := NewJWTManager("secret", time.Hour)
	_, sess, err := m.GenerateSession(UserInfo{Username: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := m.GenerateWSTicket(UserInfo{Username: "alice"}, sess)
	ticket, err := m.ValidateWSTicket(raw)
	if err != nil {
		t.Fatal(err)
	}
	owner := ticket.TicketSession()
	if owner.ExpiresAt == nil || !owner.ExpiresAt.Equal(sess.ExpiresAt.Time) {
		t.Errorf("owner expiry = %v, want the session's %v", owner.ExpiresAt, sess.ExpiresAt)
	}
}

func TestLegacyWSTicketBoundsOpenSocketLifetime(t *testing.T) {
	// A v1.4.0 ticket has exp but no sexp. Model a socket that opened
	// while the ticket was valid and is now due for a session check.
	now := time.Now()
	ticket := &Claims{
		SessionID:       "legacy-session",
		SessionIssuedAt: jwt.NewNumericDate(now.Add(-time.Hour)),
	}
	ticket.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Second))

	owner := ticket.TicketSession()
	if owner == nil {
		t.Fatal("a legacy ticket must still identify its session")
	}
	if owner.ExpiresAt == nil || !owner.ExpiresAt.Equal(ticket.ExpiresAt.Time) {
		t.Fatal("a legacy socket must use the ticket expiry as its deadline")
	}
	if newTestEnv(t).sessions.SessionActive(owner) {
		t.Error("a legacy socket must close after the ticket expires")
	}
}

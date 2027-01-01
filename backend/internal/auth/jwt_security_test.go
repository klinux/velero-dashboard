package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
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

	ticket, err := m.GenerateWSTicket(user, "session-1")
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
	ticket, _ := m.GenerateWSTicket(UserInfo{Username: "alice", Role: RoleViewer}, "session-1")
	c, err := m.ValidateWSTicket(ticket)
	if err != nil {
		t.Fatal(err)
	}
	if ttl := c.ExpiresAt.Sub(c.IssuedAt.Time); ttl > time.Minute {
		t.Fatalf("ticket lifetime %s is too long", ttl)
	}
}

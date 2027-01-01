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

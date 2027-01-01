package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims represents the JWT payload.
type Claims struct {
	jwt.RegisteredClaims
	Username string `json:"username"`
	Email    string `json:"email,omitempty"`
	Role     string `json:"role"`
	// SessionID, SessionIssuedAt and SessionExpiresAt are set on WebSocket
	// tickets: the ID (jti), issue and expiry time of the session the ticket
	// was issued for, so a ticket, and the socket it opens, is revoked and
	// expires exactly when its session does (see TicketSession).
	SessionID        string           `json:"sid,omitempty"`
	SessionIssuedAt  *jwt.NumericDate `json:"siat,omitempty"`
	SessionExpiresAt *jwt.NumericDate `json:"sexp,omitempty"`
}

// JWTManager handles JWT token generation and validation.
type JWTManager struct {
	secret     []byte
	expiration time.Duration
}

// NewJWTManager creates a new JWT manager. If secret is empty, generates a random one.
func NewJWTManager(secret string, expiration time.Duration) *JWTManager {
	if secret == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			panic("failed to generate random secret: " + err.Error())
		}
		secret = hex.EncodeToString(b)
	}
	return &JWTManager{
		secret:     []byte(secret),
		expiration: expiration,
	}
}

// Generate creates a signed session JWT for the given user.
func (m *JWTManager) Generate(user UserInfo) (string, error) {
	token, _, err := m.GenerateSession(user)
	return token, err
}

// GenerateSession creates a signed session JWT with a random session ID
// (jti), which is what logout and revocation refer to.
func (m *JWTManager) GenerateSession(user UserInfo) (string, *Claims, error) {
	now := time.Now()
	claims := &Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        randomID(),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.expiration)),
			IssuedAt:  jwt.NewNumericDate(now),
			Subject:   user.subject(),
		},
		Username: user.Username,
		Email:    user.Email,
		Role:     user.Role,
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", nil, err
	}
	return token, claims, nil
}

// Expiration is the lifetime of session tokens.
func (m *JWTManager) Expiration() time.Duration { return m.expiration }

// CSRFToken derives the anti-CSRF token for a session. It is bound to the
// session ID, so it can't be reused for another session, and it needs no
// server-side storage.
func (m *JWTManager) CSRFToken(sessionID string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte("csrf:" + sessionID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ValidCSRFToken reports whether token is the CSRF token of the session.
func (m *JWTManager) ValidCSRFToken(sessionID, token string) bool {
	if sessionID == "" || token == "" {
		return false
	}
	return hmac.Equal([]byte(token), []byte(m.CSRFToken(sessionID)))
}

func randomID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("failed to generate session id: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// WSTicketAudience marks short-lived tickets that may only open a WebSocket.
const WSTicketAudience = "velero-dashboard-ws"

// WSTicketTTL is how long a WebSocket ticket can be used to connect.
const WSTicketTTL = 30 * time.Second

// GenerateWSTicket issues a short-lived token that is only accepted by the
// /ws endpoint. Browsers can't send headers on WebSocket requests, so the
// credential has to go in the URL, where it ends up in proxy access logs;
// a ticket leaked that way expires in seconds and can't call the API.
func (m *JWTManager) GenerateWSTicket(user UserInfo, session *Claims) (string, error) {
	now := time.Now()
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(WSTicketTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			Subject:   user.subject(),
			Audience:  jwt.ClaimStrings{WSTicketAudience},
		},
		Username: user.Username,
		Email:    user.Email,
		Role:     user.Role,
	}
	if session != nil {
		// A ticket never outlives its session.
		if session.ExpiresAt != nil && session.ExpiresAt.Before(claims.ExpiresAt.Time) {
			claims.ExpiresAt = session.ExpiresAt
		}
		claims.Subject = session.Subject
		claims.SessionID = session.ID
		claims.SessionIssuedAt = session.IssuedAt
		claims.SessionExpiresAt = session.ExpiresAt
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// TicketSession returns the session identity used to check an open socket.
// It returns nil if the ticket doesn't identify a session.
func (c *Claims) TicketSession() *Claims {
	if c.SessionID == "" || c.SessionIssuedAt == nil {
		return nil
	}
	owner := &Claims{Username: c.Username}
	owner.ID = c.SessionID
	owner.Subject = c.Subject
	owner.IssuedAt = c.SessionIssuedAt
	owner.ExpiresAt = c.SessionExpiresAt
	if owner.ExpiresAt == nil {
		// v1.4.0 tickets lack sexp. Their required exp is capped at the
		// session expiry, so it safely bounds the socket during an upgrade.
		owner.ExpiresAt = c.ExpiresAt
	}
	return owner
}

// Validate parses and validates a session token. WebSocket tickets are
// rejected here, so a ticket can't be used to call the API.
func (m *JWTManager) Validate(tokenStr string) (*Claims, error) {
	claims, err := m.parse(tokenStr)
	if err != nil {
		return nil, err
	}
	for _, aud := range claims.Audience {
		if aud == WSTicketAudience {
			return nil, jwt.ErrTokenInvalidAudience
		}
	}
	return claims, nil
}

// ValidateWSTicket accepts only tokens issued by GenerateWSTicket.
func (m *JWTManager) ValidateWSTicket(tokenStr string) (*Claims, error) {
	return m.parse(tokenStr, jwt.WithAudience(WSTicketAudience))
}

func (m *JWTManager) parse(tokenStr string, opts ...jwt.ParserOption) (*Claims, error) {
	opts = append(opts,
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		return m.secret, nil
	}, opts...)
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}

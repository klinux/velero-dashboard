package auth

import (
	"crypto/rand"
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

// Generate creates a signed JWT for the given user.
func (m *JWTManager) Generate(user UserInfo) (string, error) {
	now := time.Now()
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(m.expiration)),
			IssuedAt:  jwt.NewNumericDate(now),
			Subject:   user.Username,
		},
		Username: user.Username,
		Email:    user.Email,
		Role:     user.Role,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// WSTicketAudience marks short-lived tickets that may only open a WebSocket.
const WSTicketAudience = "velero-dashboard-ws"

// WSTicketTTL is how long a WebSocket ticket can be used to connect.
const WSTicketTTL = 30 * time.Second

// GenerateWSTicket issues a short-lived token that is only accepted by the
// /ws endpoint. Browsers can't send headers on WebSocket requests, so the
// credential has to go in the URL, where it ends up in proxy access logs;
// a ticket leaked that way expires in seconds and can't call the API.
func (m *JWTManager) GenerateWSTicket(user UserInfo) (string, error) {
	now := time.Now()
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(WSTicketTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			Subject:   user.Username,
			Audience:  jwt.ClaimStrings{WSTicketAudience},
		},
		Username: user.Username,
		Email:    user.Email,
		Role:     user.Role,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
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

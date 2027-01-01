package auth

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

// SessionCookie holds the session JWT. It is HttpOnly, so scripts on the
// page (including injected ones) can't read or exfiltrate it.
const SessionCookie = "velero_session"

// CSRFHeader must carry the session's CSRF token on state-changing requests
// authenticated by the session cookie.
const CSRFHeader = "X-CSRF-Token"

// Error codes in the "code" field of JSON error responses, for clients that
// must tell these apart from a 503 sent by a proxy or load balancer.
const (
	// CodeSessionsUnavailable: the revocation list hasn't been read yet, so
	// no session is accepted or started. Retry shortly.
	CodeSessionsUnavailable = "SESSIONS_UNAVAILABLE"
	// CodeRevocationPending: a logout or admin revocation is enforced by this
	// replica, but not saved yet (it is retried in the background), so other
	// replicas may still accept the sessions for a while.
	CodeRevocationPending = "REVOCATION_PENDING"
)

// ErrSessionsUnavailable is returned when starting a session before the
// revocation list has been read.
var ErrSessionsUnavailable = errors.New("sessions are unavailable until the revocation list is loaded")

const (
	claimsContextKey = "auth_claims"
	sourceContextKey = "auth_source"
)

// Sessions issues, authenticates and revokes browser sessions.
type Sessions struct {
	jwt         *JWTManager
	revocations *Revocations
	// cookieSecure is "auto", "true" or "false". auto marks the cookie Secure
	// when the request came over HTTPS or the dashboard URL is https.
	cookieSecure string
	frontendURL  string
	logger       *zap.Logger
}

// NewSessions creates the session manager.
func NewSessions(jwtMgr *JWTManager, revocations *Revocations, cookieSecure, frontendURL string, logger *zap.Logger) *Sessions {
	if cookieSecure == "" {
		cookieSecure = "auto"
	}
	return &Sessions{
		jwt:          jwtMgr,
		revocations:  revocations,
		cookieSecure: strings.ToLower(cookieSecure),
		frontendURL:  frontendURL,
		logger:       logger,
	}
}

// JWT returns the token manager.
func (s *Sessions) JWT() *JWTManager { return s.jwt }

func (s *Sessions) secure(c *fiber.Ctx) bool {
	switch s.cookieSecure {
	case "true":
		return true
	case "false":
		return false
	}
	return c.Protocol() == "https" || strings.HasPrefix(s.frontendURL, "https://")
}

// Start creates a browser session for user, sets the HttpOnly session
// cookie, and returns the session's CSRF token. The token itself is never
// returned to the page.
func (s *Sessions) Start(c *fiber.Ctx, user UserInfo) (csrfToken string, err error) {
	if !s.Ready() {
		return "", ErrSessionsUnavailable
	}
	token, claims, err := s.jwt.GenerateSession(user)
	if err != nil {
		return "", err
	}
	c.Cookie(&fiber.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  claims.ExpiresAt.Time,
		HTTPOnly: true,
		Secure:   s.secure(c),
		// Lax: sent on same-site requests and top-level navigations only,
		// never on cross-site POST/fetch. The CSRF token covers the rest.
		SameSite: fiber.CookieSameSiteLaxMode,
	})
	s.logger.Info("Session started", zap.String("username", user.Username),
		zap.String("subject", user.subject()), zap.String("email", user.Email))
	return s.jwt.CSRFToken(claims.ID), nil
}

// IssueAPIToken creates a session for a script or API client and returns its
// token for the Authorization: Bearer header. No cookie is set. It can be
// revoked like any other session.
func (s *Sessions) IssueAPIToken(user UserInfo) (token string, expires time.Time, err error) {
	if !s.Ready() {
		return "", time.Time{}, ErrSessionsUnavailable
	}
	token, claims, err := s.jwt.GenerateSession(user)
	if err != nil {
		return "", time.Time{}, err
	}
	s.logger.Info("API token issued", zap.String("username", user.Username), zap.String("subject", user.subject()))
	return token, claims.ExpiresAt.Time, nil
}

// ClearCookie removes the session cookie from the browser.
func (s *Sessions) ClearCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   s.secure(c),
		SameSite: fiber.CookieSameSiteLaxMode,
	})
}

// authenticate returns the claims of a valid, unrevoked session from the
// session cookie or, for API clients, an "Authorization: Bearer" header.
func (s *Sessions) authenticate(c *fiber.Ctx) (claims *Claims, fromCookie bool, errMsg string) {
	token := c.Cookies(SessionCookie)
	fromCookie = token != ""
	if !fromCookie {
		h := c.Get(fiber.HeaderAuthorization)
		if h == "" {
			return nil, false, "not authenticated"
		}
		token = strings.TrimPrefix(h, "Bearer ")
		if token == h {
			return nil, false, "invalid authorization format, expected Bearer token"
		}
	}

	claims, err := s.jwt.Validate(token)
	if err != nil {
		s.logger.Debug("Session token validation failed", zap.Error(err))
		return nil, fromCookie, "invalid or expired session"
	}
	// Tokens from before sessions existed have no ID and can't be revoked.
	if claims.ID == "" {
		return nil, fromCookie, "invalid or expired session"
	}
	if s.revocations != nil && s.revocations.IsRevoked(claims) {
		return nil, fromCookie, "session has been revoked"
	}
	return claims, fromCookie, ""
}

// SessionActive reports whether the session with these claims can still be
// used: not expired and not revoked. Open WebSockets are re-checked with it.
func (s *Sessions) SessionActive(c *Claims) bool {
	if c.ExpiresAt != nil && !time.Now().Before(c.ExpiresAt.Time) {
		return false
	}
	return !s.SessionRevoked(c)
}

// Ready reports whether sessions can be checked: the revocation list has been
// read at least once. Before that every session is refused with 503.
func (s *Sessions) Ready() bool {
	return s.revocations == nil || s.revocations.Ready()
}

// Unavailable answers a request that needs sessions before they are Ready.
func Unavailable(c *fiber.Ctx) error {
	c.Set(fiber.HeaderRetryAfter, "5")
	return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
		"error": "sign-in is temporarily unavailable: the session store could not be read yet",
		"code":  CodeSessionsUnavailable,
	})
}

// SessionRevoked reports whether the session with these claims was revoked.
func (s *Sessions) SessionRevoked(c *Claims) bool {
	return s.revocations != nil && s.revocations.IsRevoked(c)
}

// Middleware requires a valid session. Requests authenticated by the
// session cookie must also send the CSRF token on state-changing methods.
func (s *Sessions) Middleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if !s.Ready() {
			// Without the revocation list a revoked session would pass.
			// Keep the cookie: it may be perfectly valid.
			return Unavailable(c)
		}
		claims, fromCookie, errMsg := s.authenticate(c)
		if claims == nil {
			if fromCookie {
				s.ClearCookie(c)
			}
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": errMsg})
		}
		if fromCookie && !isSafeMethod(c.Method()) &&
			!s.jwt.ValidCSRFToken(claims.ID, c.Get(CSRFHeader)) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "missing or invalid CSRF token"})
		}

		c.Locals(UserContextKey, &UserInfo{
			Username: claims.Username,
			Email:    claims.Email,
			Role:     claims.Role,
			Subject:  claims.Subject,
		})
		c.Locals(claimsContextKey, claims)
		if fromCookie {
			c.Locals(sourceContextKey, "cookie")
		}
		return c.Next()
	}
}

// Me returns the current user and, for cookie sessions, the CSRF token the
// frontend must send on state-changing requests.
func (s *Sessions) Me(c *fiber.Ctx) error {
	user := GetUser(c)
	if user == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "not authenticated"})
	}
	resp := fiber.Map{"username": user.Username, "email": user.Email, "role": user.Role, "subject": user.Subject}
	if claims := GetClaims(c); claims != nil && c.Locals(sourceContextKey) == "cookie" {
		resp["csrfToken"] = s.jwt.CSRFToken(claims.ID)
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(resp)
}

// Logout revokes the current session and clears the cookie.
func (s *Sessions) Logout(c *fiber.Ctx) error {
	s.ClearCookie(c)
	claims := GetClaims(c)
	if claims == nil || s.revocations == nil {
		return c.SendStatus(fiber.StatusNoContent)
	}
	if err := s.revocations.RevokeSession(c.UserContext(), claims.ID, claims.ExpiresAt.Time); err != nil {
		// Enforced on this replica and retried in the background, but not yet
		// confirmed everywhere: tell the client instead of reporting success.
		s.logger.Error("Failed to persist session revocation", zap.Error(err))
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "signed out here, but the sign-out could not be saved yet; it will be retried",
			"code":  CodeRevocationPending,
		})
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// RevokeSessions (admin) signs out every session of one user, by stable
// subject ({"subject": ...}, preferred) or by username, or of all users with
// {"all": true}.
func (s *Sessions) RevokeSessions(c *fiber.Ctx) error {
	var req struct {
		Subject  string `json:"subject"`
		Username string `json:"username"`
		All      bool   `json:"all"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if s.revocations == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "sessions are not used in this auth mode"})
	}

	var err error
	switch {
	case req.All:
		err = s.revocations.RevokeAll(c.UserContext())
	case strings.TrimSpace(req.Subject) != "":
		err = s.revocations.RevokeSubject(c.UserContext(), strings.TrimSpace(req.Subject))
	case strings.TrimSpace(req.Username) != "":
		err = s.revocations.RevokeUser(c.UserContext(), strings.TrimSpace(req.Username))
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "subject, username or all is required"})
	}
	// A follow-up /me can hit a replica that has not seen the revocation.
	// End the caller's browser session here, even if the write is pending.
	if claims := GetClaims(c); claims != nil && c.Locals(sourceContextKey) == "cookie" && s.SessionRevoked(claims) {
		s.ClearCookie(c)
		c.Set("X-Session-Revoked", "true")
	}
	actor := ""
	if u := GetUser(c); u != nil {
		actor = u.Username
	}
	fields := []zap.Field{zap.String("by", actor), zap.String("subject", req.Subject),
		zap.String("username", req.Username), zap.Bool("all", req.All)}
	if err != nil {
		// As with logout: enforced on this replica right away and retried in
		// the background, but other replicas don't know yet.
		s.logger.Error("Sessions revoked on this replica, but the revocation could not be saved yet",
			append(fields, zap.Error(err))...)
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "revoked on this replica, but the revocation could not be saved yet; it will be retried",
			"code":  CodeRevocationPending,
		})
	}
	s.logger.Info("Sessions revoked", fields...)
	return c.SendStatus(fiber.StatusNoContent)
}

// GetClaims returns the session claims of an authenticated request.
func GetClaims(c *fiber.Ctx) *Claims {
	claims, _ := c.Locals(claimsContextKey).(*Claims)
	return claims
}

func isSafeMethod(m string) bool {
	switch m {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return true
	}
	return false
}

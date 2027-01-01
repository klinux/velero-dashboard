package auth

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type localUser struct {
	Username     string
	PasswordHash string
	Role         string
}

// BasicProvider handles username/password authentication via env-configured users.
type BasicProvider struct {
	users    map[string]localUser
	sessions *Sessions
	logger   *zap.Logger
	// dummyHash is compared against when the username is unknown, so the
	// response takes as long as for a real user (see dummyHashFor).
	dummyHash []byte
}

// NewBasicProvider creates a basic auth provider. usersEnv format: "user1:bcrypt_hash:role,user2:bcrypt_hash:role"
func NewBasicProvider(usersEnv string, sessions *Sessions, logger *zap.Logger) (*BasicProvider, error) {
	users := ParseUsers(usersEnv)
	if len(users) == 0 {
		logger.Warn("AUTH_MODE=basic but no valid users configured in AUTH_USERS")
	}
	dummy, err := dummyHashFor(users, logger)
	if err != nil {
		return nil, err
	}
	return &BasicProvider{users: users, sessions: sessions, logger: logger, dummyHash: dummy}, nil
}

// dummyHashFor returns a bcrypt hash at the same cost as the configured
// users' hashes. bcrypt's time is set by its cost, so a dummy at a different
// cost (say 10 while the users' hashes are 12) would let response times tell
// unknown usernames from real ones. If the users' costs differ, the highest
// is used and a warning is logged, since those users are then told apart.
func dummyHashFor(users map[string]localUser, logger *zap.Logger) ([]byte, error) {
	cost, mixed := 0, false
	for name, u := range users {
		c, err := bcrypt.Cost([]byte(u.PasswordHash))
		if err != nil {
			logger.Warn("AUTH_USERS entry has an invalid bcrypt hash; that user can't sign in", zap.String("username", name))
			continue
		}
		if cost != 0 && c != cost {
			mixed = true
		}
		cost = max(cost, c)
	}
	if mixed {
		logger.Warn("AUTH_USERS hashes use different bcrypt costs; login response times may reveal which user is which. Re-hash them with one cost.")
	}
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}
	return bcrypt.GenerateFromPassword([]byte("velero-dashboard-dummy-password"), cost)
}

func (p *BasicProvider) Mode() string {
	return "basic"
}

func (p *BasicProvider) SetupRoutes(router fiber.Router) {
	router.Post("/auth/login", p.login)
	router.Post("/auth/token", p.apiToken)
}

func (p *BasicProvider) Middleware() fiber.Handler {
	return p.sessions.Middleware()
}

func (p *BasicProvider) Sessions() *Sessions { return p.sessions }

func (p *BasicProvider) login(c *fiber.Ctx) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	user, status, msg := p.checkCredentials(req.Username, req.Password)
	if user == nil {
		return c.Status(status).JSON(fiber.Map{"error": msg})
	}

	csrfToken, err := p.sessions.Start(c, UserInfo{Username: user.Username, Role: user.Role, Subject: user.Username})
	if err != nil {
		if errors.Is(err, ErrSessionsUnavailable) {
			return Unavailable(c)
		}
		p.logger.Error("Failed to start session", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to start session"})
	}

	c.Set(fiber.HeaderCacheControl, "no-store")
	// The session token is only in the HttpOnly cookie, never in the body.
	return c.JSON(fiber.Map{
		"username":  user.Username,
		"role":      user.Role,
		"csrfToken": csrfToken,
	})
}

// apiToken issues a Bearer token for scripts and API clients. It sets no
// cookie, so it is separate from the browser login.
func (p *BasicProvider) apiToken(c *fiber.Ctx) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	user, status, msg := p.checkCredentials(req.Username, req.Password)
	if user == nil {
		return c.Status(status).JSON(fiber.Map{"error": msg})
	}
	token, expires, err := p.sessions.IssueAPIToken(UserInfo{Username: user.Username, Role: user.Role, Subject: user.Username})
	if err != nil {
		if errors.Is(err, ErrSessionsUnavailable) {
			return Unavailable(c)
		}
		p.logger.Error("Failed to issue API token", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to issue token"})
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(fiber.Map{"token": token, "expiresAt": expires})
}

// checkCredentials returns the user, or nil with the HTTP status and message
// to reply with.
func (p *BasicProvider) checkCredentials(username, password string) (*localUser, int, string) {
	if username == "" || password == "" {
		return nil, fiber.StatusBadRequest, "username and password are required"
	}

	user, ok := p.users[username]
	if !ok {
		// Run a bcrypt comparison anyway so response time doesn't reveal
		// whether the username exists.
		_ = bcrypt.CompareHashAndPassword(p.dummyHash, []byte(password))
		p.logger.Debug("Login attempt for unknown user", zap.String("username", username))
		return nil, fiber.StatusUnauthorized, "invalid credentials"
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		p.logger.Debug("Failed password check", zap.String("username", username))
		return nil, fiber.StatusUnauthorized, "invalid credentials"
	}
	return &user, 0, ""
}

// ParseUsers parses "user1:bcrypt_hash:role,user2:bcrypt_hash:role" into a map.
func ParseUsers(env string) map[string]localUser {
	users := make(map[string]localUser)
	if env == "" {
		return users
	}
	for _, entry := range strings.Split(env, ",") {
		parts := strings.SplitN(strings.TrimSpace(entry), ":", 3)
		if len(parts) != 3 {
			continue
		}
		username, hash, role := parts[0], parts[1], parts[2]
		if role != RoleViewer && role != RoleOperator && role != RoleAdmin {
			role = RoleViewer
		}
		users[username] = localUser{
			Username:     username,
			PasswordHash: hash,
			Role:         role,
		}
	}
	return users
}

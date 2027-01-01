package auth

import "github.com/gofiber/fiber/v2"

const (
	RoleViewer   = "viewer"
	RoleOperator = "operator"
	RoleAdmin    = "admin"
)

// UserInfo represents an authenticated user.
type UserInfo struct {
	Username string `json:"username"`
	Email    string `json:"email,omitempty"`
	Role     string `json:"role"`
	// Subject is the stable identity: the Basic username, or "<iss>#<sub>"
	// for OIDC (display names and emails can change or repeat).
	Subject string `json:"subject,omitempty"`
}

func (u UserInfo) subject() string {
	if u.Subject != "" {
		return u.Subject
	}
	return u.Username
}

// AuthProvider is the interface for all auth backends.
type AuthProvider interface {
	Mode() string
	SetupRoutes(router fiber.Router)
	Middleware() fiber.Handler
	// Sessions returns the session manager, or nil when auth is disabled.
	Sessions() *Sessions
}

// RoleHierarchy returns true if userRole >= requiredRole.
func RoleHierarchy(userRole, requiredRole string) bool {
	levels := map[string]int{
		RoleViewer:   1,
		RoleOperator: 2,
		RoleAdmin:    3,
	}
	return levels[userRole] >= levels[requiredRole]
}

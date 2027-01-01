package auth

import (
	"github.com/gofiber/fiber/v2"
)

const UserContextKey = "auth_user"

// RequireRole checks that the authenticated user has at least the required role.
func RequireRole(requiredRole string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		user := GetUser(c)
		if user == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "not authenticated",
			})
		}
		if !RoleHierarchy(user.Role, requiredRole) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":    "insufficient permissions",
				"required": requiredRole,
				"current":  user.Role,
			})
		}
		return c.Next()
	}
}

// GetUser extracts the authenticated user from the Fiber context.
func GetUser(c *fiber.Ctx) *UserInfo {
	user, _ := c.Locals(UserContextKey).(*UserInfo)
	return user
}

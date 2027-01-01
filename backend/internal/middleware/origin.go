package middleware

import (
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// OriginAllowed accepts requests without an Origin (non-browser clients),
// same-origin requests (Origin host equal to one of hosts), and origins
// listed in SERVER_ALLOWED_ORIGINS.
func OriginAllowed(origin string, hosts []string, allowed []string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	for _, h := range hosts {
		if h != "" && strings.EqualFold(u.Host, h) {
			return true
		}
	}
	for _, a := range allowed {
		if a == "*" || strings.EqualFold(strings.TrimRight(a, "/"), origin) {
			return true
		}
	}
	return false
}

// RequestHosts returns the hosts a same-origin browser request may carry in
// its Origin: the Host header and, behind a proxy such as the Next.js
// frontend, X-Forwarded-Host. A cross-site page can't set X-Forwarded-Host
// without a CORS preflight, which is refused for unknown origins.
func RequestHosts(c *fiber.Ctx) []string {
	hosts := []string{string(c.Request().Host())}
	if fwd := c.Get(fiber.HeaderXForwardedHost); fwd != "" {
		for _, h := range strings.Split(fwd, ",") {
			hosts = append(hosts, strings.TrimSpace(h))
		}
	}
	return hosts
}

// RejectCrossSite refuses state-changing requests from other sites, whatever
// the auth mode. It backs up the CSRF token and SameSite cookies, and it is
// the only CSRF protection when AUTH_MODE=none.
func RejectCrossSite(allowed []string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			return c.Next()
		}
		origin := c.Get(fiber.HeaderOrigin)
		if origin != "" {
			if !OriginAllowed(origin, RequestHosts(c), allowed) {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "cross-site request refused"})
			}
			return c.Next()
		}
		// No Origin: older browsers, or non-browser clients. Browsers that
		// send Fetch Metadata still tell us if the request is cross-site.
		if c.Get("Sec-Fetch-Site") == "cross-site" {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "cross-site request refused"})
		}
		return c.Next()
	}
}

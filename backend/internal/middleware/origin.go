package middleware

import (
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// normalizeOrigin returns scheme://host[:port] in lower case, without the
// default port, or "" if origin is not a valid http(s) origin.
func normalizeOrigin(origin string) string {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(origin), "/"))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	if (scheme == "http" && strings.HasSuffix(host, ":80")) || (scheme == "https" && strings.HasSuffix(host, ":443")) {
		host = host[:strings.LastIndex(host, ":")]
	}
	return scheme + "://" + host
}

// OriginAllowed accepts requests without an Origin (non-browser clients),
// requests whose Origin is exactly one of the request's own origins
// (scheme, host and port), and origins listed in SERVER_ALLOWED_ORIGINS.
func OriginAllowed(origin string, self []string, allowed []string) bool {
	if origin == "" {
		return true
	}
	o := normalizeOrigin(origin)
	if o == "" {
		return false
	}
	for _, s := range self {
		if s != "" && normalizeOrigin(s) == o {
			return true
		}
	}
	for _, a := range allowed {
		if a == "*" || normalizeOrigin(a) == o {
			return true
		}
	}
	return false
}

// RequestOrigins returns the origins a same-origin browser request can carry:
// the request's scheme and Host and, only when the connection comes from a
// configured trusted proxy (SERVER_TRUSTED_PROXIES), X-Forwarded-Host, as
// set by the Next.js frontend or an ingress in front of the backend.
func RequestOrigins(c *fiber.Ctx, trustForwarded bool) []string {
	scheme := c.Protocol()
	origins := []string{scheme + "://" + string(c.Request().Host())}
	if trustForwarded && c.IsProxyTrusted() {
		if fwd := c.Get(fiber.HeaderXForwardedHost); fwd != "" {
			for _, h := range strings.Split(fwd, ",") {
				origins = append(origins, scheme+"://"+strings.TrimSpace(h))
			}
		}
	}
	return origins
}

// RejectCrossSite refuses state-changing requests from other sites, whatever
// the auth mode. It backs up the CSRF token and SameSite cookies, and it is
// the only CSRF protection when AUTH_MODE=none.
func RejectCrossSite(allowed []string, trustForwarded bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			return c.Next()
		}
		origin := c.Get(fiber.HeaderOrigin)
		if origin != "" {
			if !OriginAllowed(origin, RequestOrigins(c, trustForwarded), allowed) {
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

package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

// OIDCConfig holds OIDC provider configuration.
type OIDCConfig struct {
	Issuer         string
	ClientID       string
	ClientSecret   string
	RedirectURL    string
	RoleClaim      string
	AdminGroups    []string
	OperatorGroups []string
	DefaultRole    string
	FrontendURL    string
}

// OIDCProvider handles OIDC authentication.
type OIDCProvider struct {
	provider     *oidc.Provider
	oauth2Config oauth2.Config
	verifier     *oidc.IDTokenVerifier
	cfg          OIDCConfig
	sessions     *Sessions
	logger       *zap.Logger
}

// NewOIDCProvider creates a new OIDC auth provider.
func NewOIDCProvider(cfg OIDCConfig, sessions *Sessions, logger *zap.Logger) (*OIDCProvider, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, err
	}

	scopes := []string{oidc.ScopeOpenID, "profile", "email"}
	if cfg.RoleClaim == "groups" {
		scopes = append(scopes, "groups")
	}

	oauth2Config := oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		RedirectURL:  cfg.RedirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       scopes,
	}

	verifier := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID})

	return &OIDCProvider{
		provider:     provider,
		oauth2Config: oauth2Config,
		verifier:     verifier,
		cfg:          cfg,
		sessions:     sessions,
		logger:       logger,
	}, nil
}

func (p *OIDCProvider) Mode() string {
	return "oidc"
}

func (p *OIDCProvider) SetupRoutes(router fiber.Router) {
	router.Get("/auth/oidc/login", p.login)
	router.Get("/auth/oidc/callback", p.callback)
}

func (p *OIDCProvider) Middleware() fiber.Handler {
	return p.sessions.Middleware()
}

func (p *OIDCProvider) Sessions() *Sessions { return p.sessions }

const oidcFlowCookie = "oidc_flow"

func (p *OIDCProvider) secureCookies(c *fiber.Ctx) bool {
	return c.Protocol() == "https" || strings.HasPrefix(p.cfg.RedirectURL, "https://")
}

func (p *OIDCProvider) login(c *fiber.Ctx) error {
	state := generateState()
	nonce := generateState()
	verifier := oauth2.GenerateVerifier()

	// state, nonce and PKCE verifier travel together in one short-lived,
	// HttpOnly cookie bound to this browser.
	c.Cookie(&fiber.Cookie{
		Name:     oidcFlowCookie,
		Value:    state + "." + nonce + "." + verifier,
		Path:     "/api/auth/oidc",
		MaxAge:   300, // 5 minutes
		HTTPOnly: true,
		Secure:   p.secureCookies(c),
		SameSite: "Lax",
	})

	authURL := p.oauth2Config.AuthCodeURL(state,
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(verifier),
	)
	return c.Redirect(authURL, fiber.StatusTemporaryRedirect)
}

func (p *OIDCProvider) callback(c *fiber.Ctx) error {
	code := c.Query("code")
	state := c.Query("state")

	if code == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "missing code parameter"})
	}

	flow := strings.SplitN(c.Cookies(oidcFlowCookie), ".", 3)

	// Clear the flow cookie whatever happens next: it is single-use.
	c.Cookie(&fiber.Cookie{
		Name:     oidcFlowCookie,
		Value:    "",
		Path:     "/api/auth/oidc",
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   p.secureCookies(c),
		SameSite: "Lax",
	})

	// The state cookie is mandatory: without it the login was not started by
	// this browser (login CSRF).
	if len(flow) != 3 || state == "" ||
		subtle.ConstantTimeCompare([]byte(state), []byte(flow[0])) != 1 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid state parameter"})
	}
	expectedNonce, verifier := flow[1], flow[2]

	ctx, cancel := context.WithTimeout(c.UserContext(), 15*time.Second)
	defer cancel()

	oauth2Token, err := p.oauth2Config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		p.logger.Error("OIDC token exchange failed", zap.Error(err))
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "token exchange failed"})
	}

	rawIDToken, ok := oauth2Token.Extra("id_token").(string)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "no id_token in response"})
	}

	idToken, err := p.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		p.logger.Error("OIDC token verification failed", zap.Error(err))
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "token verification failed"})
	}

	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(expectedNonce)) != 1 {
		p.logger.Warn("OIDC nonce mismatch")
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "token verification failed"})
	}

	var claims map[string]interface{}
	if err := idToken.Claims(&claims); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to parse claims"})
	}

	email, _ := claims["email"].(string)
	name, _ := claims["name"].(string)
	if name == "" {
		name = email
	}

	role := p.resolveRole(claims)

	// iss+sub is the only stable, unique identity in OIDC; name and email can
	// change or be shared, so revocation uses the subject.
	subject := idToken.Issuer + "#" + idToken.Subject
	if _, err := p.sessions.Start(c, UserInfo{Username: name, Email: email, Role: role, Subject: subject}); err != nil {
		if errors.Is(err, ErrSessionsUnavailable) {
			return Unavailable(c)
		}
		p.logger.Error("Failed to start session", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to start session"})
	}

	// The session is in an HttpOnly cookie; nothing sensitive goes in the URL.
	// The callback page loads the user (and CSRF token) from /api/auth/me.
	return c.Redirect(strings.TrimRight(p.cfg.FrontendURL, "/")+"/auth/callback", fiber.StatusSeeOther)
}

func (p *OIDCProvider) resolveRole(claims map[string]interface{}) string {
	groups := extractGroups(claims, p.cfg.RoleClaim)

	for _, g := range groups {
		for _, admin := range p.cfg.AdminGroups {
			if strings.EqualFold(g, admin) {
				return RoleAdmin
			}
		}
	}
	for _, g := range groups {
		for _, op := range p.cfg.OperatorGroups {
			if strings.EqualFold(g, op) {
				return RoleOperator
			}
		}
	}
	return p.cfg.DefaultRole
}

func extractGroups(claims map[string]interface{}, claimKey string) []string {
	val, ok := claims[claimKey]
	if !ok {
		return nil
	}
	switch v := val.(type) {
	case []interface{}:
		groups := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				groups = append(groups, s)
			}
		}
		return groups
	case string:
		return strings.Split(v, ",")
	}
	return nil
}

func generateState() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("failed to generate random state: " + err.Error())
	}
	return hex.EncodeToString(b)
}

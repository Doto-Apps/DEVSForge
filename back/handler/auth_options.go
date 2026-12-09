package handler

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"devsforge/config"
	"devsforge/response"

	"github.com/gofiber/fiber/v2"
)

var authHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func randomAuthCode() string {
	var code [32]byte
	rand.Read(code[:])
	return base64.RawURLEncoding.EncodeToString(code[:])
}

func validAuthCode(code string) bool {
	if len(code) != base64.RawURLEncoding.EncodedLen(32) {
		return false
	}
	_, err := base64.RawURLEncoding.Strict().DecodeString(code)
	return err == nil
}

func authURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil
	}
	if u.Scheme == "https" {
		return u
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		if u.Scheme == "http" {
			return u
		}
	}
	return nil
}

func frontendRoute(cfg config.AuthConfig, path string) string {
	return strings.TrimRight(cfg.FrontendURL, "/") + path
}

func githubEnabled(cfg config.AuthConfig) bool {
	return cfg.GitHubClientID != "" && cfg.GitHubClientSecret != "" &&
		authURL(cfg.GitHubCallbackURL) != nil && authURL(cfg.FrontendURL) != nil
}

func passwordResetEnabled(cfg config.AuthConfig) bool {
	_, err := mail.ParseAddress(cfg.ResendFromEmail)
	return cfg.ResendAPIKey != "" && err == nil && authURL(cfg.FrontendURL) != nil
}

// @Summary Get available authentication options
// @Tags Auth
// @Produce json
// @Success 200 {object} response.AuthOptionsResponse
// @Router /auth/options [get]
func getAuthOptions(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	cfg := config.Get().Auth
	return c.JSON(response.AuthOptionsResponse{
		GitHub:        githubEnabled(cfg),
		PasswordReset: passwordResetEnabled(cfg),
	})
}

func authError(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"message": message})
}

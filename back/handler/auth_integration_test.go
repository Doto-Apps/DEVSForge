package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"devsforge/config"
	"devsforge/database"
	"devsforge/model"
	"devsforge/response"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-migrate/migrate/v4"
	"github.com/stretchr/testify/require"
	postgrescontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type authTestTransport func(*http.Request) (*http.Response, error)

func (transport authTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestGitHubSignInRequiresConfiguration(t *testing.T) {
	cfg := &config.Get().Auth
	previous := *cfg
	t.Cleanup(func() { *cfg = previous })
	configured := config.AuthConfig{
		FrontendURL:        "http://localhost:5173",
		GitHubCallbackURL:  "http://localhost:3000/auth/github/callback",
		GitHubClientID:     "test-client",
		GitHubClientSecret: "test-secret",
		ResendAPIKey:       "test-key",
		ResendFromEmail:    "accounts@example.test",
	}
	app := fiber.New()
	SetupAuthRoutes(app)
	for _, test := range []struct {
		name string
		omit func(*config.AuthConfig)
	}{
		{"all settings", func(cfg *config.AuthConfig) { *cfg = config.AuthConfig{} }},
		{"client ID", func(cfg *config.AuthConfig) { cfg.GitHubClientID = "" }},
		{"client secret", func(cfg *config.AuthConfig) { cfg.GitHubClientSecret = "" }},
		{"callback URL", func(cfg *config.AuthConfig) { cfg.GitHubCallbackURL = "" }},
		{"frontend URL", func(cfg *config.AuthConfig) { cfg.FrontendURL = "" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			*cfg = configured
			test.omit(cfg)
			res, err := app.Test(httptest.NewRequest(http.MethodGet, "/auth/options", nil))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, res.Body.Close()) })
			require.Equal(t, http.StatusOK, res.StatusCode)
			var options response.AuthOptionsResponse
			require.NoError(t, json.NewDecoder(res.Body).Decode(&options))
			require.False(t, options.GitHub)
			require.Equal(t, cfg.FrontendURL != "", options.PasswordReset)
			for _, route := range []struct{ method, path string }{
				{http.MethodGet, "/auth/github"},
				{http.MethodGet, "/auth/github/callback"},
				{http.MethodPost, "/auth/github/session"},
			} {
				res, err := app.Test(httptest.NewRequest(route.method, route.path, nil))
				require.NoError(t, err)
				require.NoError(t, res.Body.Close())
				require.Equal(t, http.StatusServiceUnavailable, res.StatusCode, route.path)
			}
		})
	}
}

func TestGitHubSignInAndPasswordReset(t *testing.T) {
	ctx := context.Background()
	container, err := postgrescontainer.Run(ctx, "postgres:17-alpine", postgrescontainer.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, container.Terminate(ctx)) })
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	path, err := filepath.Abs("../database/migrations")
	require.NoError(t, err)
	migration, err := migrate.New("file://"+path, dsn)
	require.NoError(t, err)
	t.Cleanup(func() {
		sourceErr, dbErr := migration.Close()
		require.NoError(t, sourceErr)
		require.NoError(t, dbErr)
	})
	require.NoError(t, migration.Migrate(11))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	hash, err := hashPassword("old-password")
	require.NoError(t, err)
	localUser := model.User{Username: "existing", Email: "Owner@example.test", Password: hash}
	require.NoError(t, db.Create(&localUser).Error)
	require.NoError(t, migration.Up())

	cfg := &config.Get().Auth
	oldConfig, oldClient, oldDB := *cfg, authHTTPClient, database.DB
	t.Cleanup(func() { *cfg, authHTTPClient, database.DB = oldConfig, oldClient, oldDB })
	*cfg = config.AuthConfig{
		FrontendURL:        "https://app.example.test",
		GitHubCallbackURL:  "https://api.example.test/auth/github/callback",
		GitHubClientID:     "test-client",
		GitHubClientSecret: "test-secret",
		ResendAPIKey:       "test-key",
		ResendFromEmail:    "accounts@example.test",
	}
	database.DB = db
	verifier := randomAuthCode()
	githubProfile := `{"id":123,"login":"github-user"}`
	githubEmail := `[{"email":"github@example.test","primary":true,"verified":true}]`
	emailMessages := make(chan map[string]any, 1)
	authHTTPClient = &http.Client{Transport: authTestTransport(func(req *http.Request) (*http.Response, error) {
		body := "{}"
		switch req.URL.String() {
		case "https://github.com/login/oauth/access_token":
			require.NoError(t, req.ParseForm())
			require.Equal(t, verifier, req.Form.Get("code_verifier"))
			require.Equal(t, cfg.GitHubCallbackURL, req.Form.Get("redirect_uri"))
			body = `{"access_token":"test-github-token"}`
		case "https://api.github.com/user":
			body = githubProfile
		case "https://api.github.com/user/emails?per_page=100":
			body = githubEmail
		case "https://api.resend.com/emails":
			var message map[string]any
			if err := json.NewDecoder(req.Body).Decode(&message); err != nil {
				return nil, err
			}
			emailMessages <- message
		default:
			t.Errorf("unexpected provider request to %s", req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	app := fiber.New()
	SetupAuthRoutes(app)
	call := func(method, path, body string, status int, cookie *http.Cookie) *http.Response {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := app.Test(req, -1)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, res.Body.Close()) })
		require.Equal(t, status, res.StatusCode)
		return res
	}
	start := call("GET", "/auth/github?code_challenge="+verifier, "", 302, nil)
	authorization, err := start.Location()
	require.NoError(t, err)
	require.Equal(t, "user:email", authorization.Query().Get("scope"))
	require.Equal(t, "S256", authorization.Query().Get("code_challenge_method"))
	cookie := start.Cookies()[0]
	require.True(t, cookie.HttpOnly && cookie.Secure)
	callback := "/auth/github/callback?code=example-code&state=" + authorization.Query().Get("state")
	require.Contains(t, call("GET", callback, "", 302, nil).Header.Get("Location"), "#error=invalid_state")
	require.Equal(t, cfg.FrontendURL+"/auth/github/callback#code=example-code",
		call("GET", callback, "", 302, cookie).Header.Get("Location"))
	githubBody := `{"code":"example-code","codeVerifier":"` + verifier + `"}`
	githubLogin := call("POST", "/auth/github/session", githubBody, 200, nil)
	var githubSession response.LoginResponse
	require.NoError(t, json.NewDecoder(githubLogin.Body).Decode(&githubSession))
	require.NotEmpty(t, githubSession.AccessToken)
	require.Equal(t, "github-user", githubSession.Username)
	githubProfile = `{"id":123,"login":"renamed"}`
	githubEmail = `[]`
	githubLogin = call("POST", "/auth/github/session", githubBody, 200, nil)
	require.NoError(t, json.NewDecoder(githubLogin.Body).Decode(&githubSession))
	require.Equal(t, "github-user", githubSession.Username)
	githubProfile = `{"id":456,"login":"another-user"}`
	githubEmail = `[{"email":"owner@example.test","primary":true,"verified":true}]`
	call("POST", "/auth/github/session", githubBody, 409, nil)

	login := call("POST", "/auth/login", `{"identity":"Owner@example.test","password":"old-password"}`, 200, nil)
	var localSession response.LoginResponse
	require.NoError(t, json.NewDecoder(login.Body).Decode(&localSession))
	call("POST", "/auth/password/forgot", `{"email":"owner@example.test"}`, 202, nil)
	var message map[string]any
	select {
	case message = <-emailMessages:
	case <-time.After(5 * time.Second):
		t.Fatal("no password reset email was sent")
	}
	require.Equal(t, []any{localUser.Email}, message["to"])
	link, err := url.Parse(strings.Split(message["text"].(string), "\n\n")[1])
	require.NoError(t, err)
	require.Equal(t, "/reset-password", link.Path)
	fragment, err := url.ParseQuery(link.Fragment)
	require.NoError(t, err)
	resetBody := `{"token":"` + fragment.Get("token") + `","password":"new-password"}`
	call("POST", "/auth/password/reset", resetBody, 204, nil)
	call("POST", "/auth/password/reset", resetBody, 400, nil)
	call("POST", "/auth/refresh", `{"refreshToken":"`+localSession.RefreshToken+`"}`, 401, nil)
	call("POST", "/auth/login", `{"identity":"Owner@example.test","password":"old-password"}`, 401, nil)
	call("POST", "/auth/login", `{"identity":"Owner@example.test","password":"new-password"}`, 200, nil)
}

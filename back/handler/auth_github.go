package handler

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"devsforge/config"
	"devsforge/database"
	"devsforge/model"
	"devsforge/request"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const githubStateTTL = 10 * time.Minute

var (
	errGitHubEmailRequired = errors.New("GitHub account has no verified primary email")
	errGitHubEmailInUse    = errors.New("email belongs to an existing account")
)

func githubStateCookie(cfg config.AuthConfig, value string, maxAge int) *fiber.Cookie {
	secure := authURL(cfg.GitHubCallbackURL).Scheme == "https"
	name := "devsforge_github_state"
	if secure {
		name = "__Host-" + name
	}
	return &fiber.Cookie{
		Name: name, Value: value, MaxAge: maxAge, Path: "/",
		HTTPOnly: true, Secure: secure, SameSite: fiber.CookieSameSiteLaxMode,
	}
}

// @Summary Start GitHub sign-in
// @Tags Auth
// @Param code_challenge query string true "SHA-256 PKCE challenge"
// @Success 302
// @Failure 400 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /auth/github [get]
func startGitHubLogin(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	cfg := config.Get().Auth
	if !githubEnabled(cfg) {
		return authError(c, fiber.StatusServiceUnavailable, "GitHub sign-in is unavailable.")
	}
	challenge := c.Query("code_challenge")
	if !validAuthCode(challenge) {
		return authError(c, fiber.StatusBadRequest, "Invalid GitHub sign-in request.")
	}
	state := randomAuthCode()
	c.Cookie(githubStateCookie(cfg, state, int(githubStateTTL.Seconds())))
	query := url.Values{
		"client_id":             {cfg.GitHubClientID},
		"redirect_uri":          {cfg.GitHubCallbackURL},
		"scope":                 {"user:email"},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	return c.Redirect("https://github.com/login/oauth/authorize?" + query.Encode())
}

// @Summary Return to DEVSForge after GitHub authorization
// @Tags Auth
// @Param state query string true "OAuth state"
// @Param code query string false "GitHub authorization code"
// @Success 302
// @Router /auth/github/callback [get]
func githubCallback(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	cfg := config.Get().Auth
	if !githubEnabled(cfg) {
		return authError(c, fiber.StatusServiceUnavailable, "GitHub sign-in is unavailable.")
	}
	returnURL := frontendRoute(cfg, "/auth/github/callback")
	cookie := githubStateCookie(cfg, "", -1)
	state := c.Query("state")
	if !validAuthCode(state) || subtle.ConstantTimeCompare([]byte(state), []byte(c.Cookies(cookie.Name))) != 1 {
		return c.Redirect(returnURL + "#error=invalid_state")
	}
	c.Cookie(cookie)
	code := c.Query("code")
	if code == "" || c.Query("error") != "" {
		return c.Redirect(returnURL + "#error=denied")
	}
	// The verifier stays in the initiating tab. GitHub enforces single use of the code.
	return c.Redirect(returnURL + "#" + url.Values{"code": {code}}.Encode())
}

// @Summary Complete GitHub sign-in
// @Tags Auth
// @Accept json
// @Produce json
// @Param input body request.GitHubLoginRequest true "GitHub authorization code and PKCE verifier"
// @Success 200 {object} response.LoginResponse
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 422 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Failure 502 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /auth/github/session [post]
func githubSession(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	cfg := config.Get().Auth
	if !githubEnabled(cfg) {
		return authError(c, fiber.StatusServiceUnavailable, "GitHub sign-in is unavailable.")
	}
	var input request.GitHubLoginRequest
	if err := c.BodyParser(&input); err != nil || input.Code == "" || len(input.Code) > 1024 || !validAuthCode(input.CodeVerifier) {
		return authError(c, fiber.StatusBadRequest, "Invalid GitHub sign-in request.")
	}
	ctx, cancel := context.WithTimeout(c.UserContext(), 15*time.Second)
	defer cancel()
	token, err := exchangeGitHubCode(ctx, cfg, input)
	if err != nil {
		return authError(c, fiber.StatusUnauthorized, "GitHub sign-in expired or failed. Try again.")
	}
	user, err := findOrCreateGitHubUser(ctx, token)
	switch {
	case errors.Is(err, errGitHubEmailInUse):
		return authError(c, fiber.StatusConflict, "This email already belongs to a DEVSForge account. Sign in with your existing method.")
	case errors.Is(err, errGitHubEmailRequired):
		return authError(c, fiber.StatusUnprocessableEntity, "Verify your primary email on GitHub and try again.")
	case err != nil:
		slog.Warn("Failed to resolve GitHub user", "error", err)
		return authError(c, fiber.StatusBadGateway, "GitHub sign-in failed. Try again.")
	}
	session, err := issueSession(database.DB.WithContext(ctx), &user)
	if err != nil {
		return authError(c, fiber.StatusInternalServerError, "Unable to create a DEVSForge session.")
	}
	return c.JSON(session)
}

func exchangeGitHubCode(ctx context.Context, cfg config.AuthConfig, input request.GitHubLoginRequest) (string, error) {
	form := url.Values{
		"client_id":     {cfg.GitHubClientID},
		"client_secret": {cfg.GitHubClientSecret},
		"redirect_uri":  {cfg.GitHubCallbackURL},
		"code":          {input.Code},
		"code_verifier": {input.CodeVerifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var result struct {
		AccessToken string `json:"access_token"`
	}
	if err := readGitHubResponse(req, &result); err != nil {
		return "", err
	}
	if result.AccessToken == "" {
		return "", errors.New("GitHub did not return an access token")
	}
	return result.AccessToken, nil
}

func getGitHubJSON(ctx context.Context, token, endpoint string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com"+endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	return readGitHubResponse(req, result)
}

func readGitHubResponse(req *http.Request, result any) error {
	res, err := authHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub responded with HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(result)
}

func findOrCreateGitHubUser(ctx context.Context, token string) (model.User, error) {
	var profile struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if err := getGitHubJSON(ctx, token, "/user", &profile); err != nil {
		return model.User{}, err
	}
	if profile.ID <= 0 || profile.Login == "" || len(profile.Login) > 50 {
		return model.User{}, errors.New("invalid GitHub profile")
	}
	db := database.DB.WithContext(ctx)
	var user model.User
	err := db.First(&user, "github_id = ?", profile.ID).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return user, err
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := getGitHubJSON(ctx, token, "/user/emails?per_page=100", &emails); err != nil {
		return model.User{}, err
	}
	for _, email := range emails {
		if email.Primary && email.Verified && len(email.Email) <= 255 && valid(email.Email) {
			return createGitHubUser(db, profile.ID, profile.Login, strings.ToLower(email.Email))
		}
	}
	return model.User{}, errGitHubEmailRequired
}

func createGitHubUser(db *gorm.DB, id int64, login, email string) (model.User, error) {
	// Resolve simultaneous sign-ups by the stable GitHub ID. An existing local
	// account must authenticate with its own credentials.
	for _, username := range []string{login, "github-" + strconv.FormatInt(id, 10), "github-" + randomAuthCode()} {
		var user model.User
		err := db.First(&user, "github_id = ?", id).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return user, err
		}
		var emailCount int64
		if err := db.Model(&model.User{}).Where("lower(email) = ? AND github_id IS DISTINCT FROM ?", email, id).Count(&emailCount).Error; err != nil {
			return model.User{}, err
		}
		if emailCount > 0 {
			return model.User{}, errGitHubEmailInUse
		}
		record := struct {
			model.User `gorm:"embedded"`
			GitHubID   int64 `gorm:"column:github_id"`
		}{User: model.User{Username: username, Email: email}, GitHubID: id}
		result := db.Table("users").Clauses(clause.OnConflict{DoNothing: true}).Create(&record)
		if result.Error != nil || result.RowsAffected == 1 {
			return record.User, result.Error
		}
	}
	return model.User{}, errors.New("could not create GitHub account")
}

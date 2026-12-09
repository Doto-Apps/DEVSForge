package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"devsforge/config"
	"devsforge/database"
	"devsforge/model"
	"devsforge/request"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	passwordResetTTL      = 30 * time.Minute
	passwordResetCooldown = time.Minute
)

var passwordResetMailSlots = make(chan struct{}, 10)

// @Summary Request a password reset email
// @Tags Auth
// @Accept json
// @Produce json
// @Param input body request.ForgotPasswordRequest true "Account email"
// @Success 202
// @Failure 400 {object} map[string]any
// @Failure 429 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /auth/password/forgot [post]
func forgotPassword(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	cfg := config.Get().Auth
	if !passwordResetEnabled(cfg) {
		return authError(c, fiber.StatusServiceUnavailable, "Password reset email is unavailable.")
	}
	var input request.ForgotPasswordRequest
	if err := c.BodyParser(&input); err != nil {
		return authError(c, fiber.StatusBadRequest, "Enter your account email address.")
	}
	email := strings.TrimSpace(input.Email)
	if len(email) > 255 || !valid(email) {
		return authError(c, fiber.StatusBadRequest, "Enter your account email address.")
	}
	select {
	case passwordResetMailSlots <- struct{}{}:
	default:
		return authError(c, fiber.StatusTooManyRequests, "Too many requests. Try again shortly.")
	}
	// Respond before looking up the account or contacting the email provider.
	go func() {
		defer func() { <-passwordResetMailSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := deliverPasswordReset(ctx, cfg, email); err != nil {
			slog.Warn("Failed to send password reset email", "error", err)
		}
	}()
	return c.Status(fiber.StatusAccepted).Send(nil)
}

func deliverPasswordReset(ctx context.Context, cfg config.AuthConfig, email string) error {
	db := database.DB.WithContext(ctx)
	var users []model.User
	if err := db.Select("id", "email").Where("lower(email) = lower(?) AND password <> ''", email).
		Clauses(clause.OrderBy{Expression: clause.Expr{SQL: "(email = ?) DESC", Vars: []any{email}}}).
		Limit(2).Find(&users).Error; err != nil {
		return err
	}
	if len(users) == 0 || (len(users) > 1 && users[0].Email != email) {
		return nil
	}
	user := users[0]
	token := randomAuthCode()
	now := time.Now()
	result := db.Model(&model.User{}).
		Where("id = ? AND email = ? AND password <> ''", user.ID, user.Email).
		Where("password_reset_requested_at IS NULL OR password_reset_requested_at <= ?", now.Add(-passwordResetCooldown)).
		UpdateColumns(map[string]any{
			"password_reset_token_hash":   passwordResetHash(token),
			"password_reset_expires_at":   now.Add(passwordResetTTL),
			"password_reset_requested_at": now,
		})
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	link := frontendRoute(cfg, "/reset-password") + "#" + url.Values{"token": {token}}.Encode()
	return sendPasswordResetEmail(ctx, cfg, user.Email, link)
}

func sendPasswordResetEmail(ctx context.Context, cfg config.AuthConfig, recipient, link string) error {
	payload, err := json.Marshal(struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
	}{
		From:    cfg.ResendFromEmail,
		To:      []string{recipient},
		Subject: "Reset your DEVSForge password",
		Text: "Use the link below to choose a new password for your DEVSForge account. It expires in 30 minutes and can be used once.\n\n" +
			link + "\n\nIf you didn't request this email, you can ignore it.",
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := authHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("unexpected response from Resend: HTTP %d", res.StatusCode)
	}
	return nil
}

func passwordResetHash(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// @Summary Reset a password using a single-use token
// @Tags Auth
// @Accept json
// @Produce json
// @Param input body request.ResetPasswordRequest true "Reset token and new password"
// @Success 204
// @Failure 400 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /auth/password/reset [post]
func resetPassword(c *fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	var input request.ResetPasswordRequest
	if err := c.BodyParser(&input); err != nil || !validAuthCode(input.Token) {
		return authError(c, fiber.StatusBadRequest, "This reset link is invalid or has expired.")
	}
	passwordLength := utf8.RuneCountInString(input.Password)
	if passwordLength < 6 || passwordLength > 50 || len(input.Password) > 72 {
		return authError(c, fiber.StatusBadRequest, "Use 6 to 50 characters and at most 72 bytes for your password.")
	}
	db := database.DB.Model(&model.User{}).
		Where("password_reset_token_hash = ? AND password_reset_expires_at > NOW() AND password <> ''", passwordResetHash(input.Token)).
		Session(&gorm.Session{})
	var user model.User
	err := db.Select("id").Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return authError(c, fiber.StatusBadRequest, "This reset link is invalid or has expired.")
	}
	if err != nil {
		return authError(c, fiber.StatusInternalServerError, "Unable to reset your password.")
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		return authError(c, fiber.StatusInternalServerError, "Unable to reset your password.")
	}
	result := db.Where("id = ?", user.ID).Updates(map[string]any{
		"password":                  hash,
		"password_reset_token_hash": nil,
		"password_reset_expires_at": nil,
		"refresh_token":             "",
	})
	if result.Error != nil {
		return authError(c, fiber.StatusInternalServerError, "Unable to reset your password.")
	}
	if result.RowsAffected != 1 {
		return authError(c, fiber.StatusBadRequest, "This reset link is invalid or has expired.")
	}
	return c.Status(fiber.StatusNoContent).Send(nil)
}

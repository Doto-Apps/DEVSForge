// Package handler provides HTTP handlers and route handlers for the API.
package handler

import (
	"errors"
	"net/mail"
	"time"

	"devsforge/config"
	"devsforge/database"
	"devsforge/middleware"
	"devsforge/model"
	"devsforge/request"
	"devsforge/response"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var jwtSecret = []byte(config.Get().Auth.JWTSecret)
var refreshSecret = []byte(config.Get().Auth.RefreshTokenSecret)

// SetupAuthRoutes defines the authentication routes.
func SetupAuthRoutes(app *fiber.App) {
	group := app.Group("/auth")
	group.Get("/options", getAuthOptions)
	group.Get("/github", startGitHubLogin)
	group.Get("/github/callback", githubCallback)
	group.Post("/github/session", githubSession)
	group.Post("/password/forgot", forgotPassword)
	group.Post("/password/reset", resetPassword)
	group.Post("/login", login)
	group.Post("/refresh", refreshToken)
	group.Post("/logout", logout)
	group.Post("/register", register)
	group.Get("/me", middleware.Protected(), getCurrentUser)
}

// @Summary		Register a new user
// @Description	Registers a new user with the provided username, email, and password.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			input	body		request.RegisterRequest	true	"Register Request"
// @Success		200		{object}	response.RegisterResponse
// @Failure		400		{object}	map[string]any
// @Failure		409		{object}	map[string]any
// @Failure		500		{object}	map[string]any
// @Router			/auth/register [post]
func register(c *fiber.Ctx) error {
	input := new(request.RegisterRequest)
	if err := c.BodyParser(input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "Invalid request", "errors": err.Error()})
	}

	validate := validator.New()
	if err := validate.Struct(input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid request body", "errors": err.Error()})
	}

	db := database.DB
	var existingUser model.User

	// Check if the email or username already exists
	if err := db.Where("email = ? OR username = ?", input.Email, input.Username).First(&existingUser).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"status": "error", "message": "Username or Email already taken"})
	}

	// Hash the password
	hash, err := hashPassword(input.Password)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": "Couldn't hash password", "errors": err.Error()})
	}

	// Create the user
	user := model.User{
		Username: input.Username,
		Email:    input.Email,
		Password: hash,
	}

	var session response.LoginResponse
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		var err error
		session, err = issueSession(tx, &user)
		return err
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": "Couldn't create user"})
	}

	return c.JSON(response.RegisterResponse{
		AccessToken:  session.AccessToken,
		RefreshToken: session.RefreshToken,
		User:         authUser(user),
	})
}

// HashPassword hashes the password using bcrypt.
func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}

// CheckPasswordHash verifies the password hash.
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func getUserByEmail(e string) (*model.User, error) {
	db := database.DB
	var user model.User
	if err := db.Where(&model.User{Email: e}).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

func getUserByUsername(u string) (*model.User, error) {
	db := database.DB
	var user model.User
	if err := db.Where(&model.User{Username: u}).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

func valid(email string) bool {
	_, err := mail.ParseAddress(email)
	return err == nil
}

// GenerateToken generates a JWT token.
func generateToken(userID string, secret []byte, duration time.Duration) (string, error) {
	claims := jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(duration).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

func issueSession(db *gorm.DB, user *model.User) (response.LoginResponse, error) {
	accessToken, err := generateToken(user.ID, jwtSecret, 15*time.Minute)
	if err != nil {
		return response.LoginResponse{}, err
	}
	refreshToken, err := generateToken(user.ID, refreshSecret, 7*24*time.Hour)
	if err != nil {
		return response.LoginResponse{}, err
	}
	// A password reset may have happened since the credentials were checked.
	result := db.Model(&model.User{}).Where("id = ? AND password = ?", user.ID, user.Password).
		UpdateColumn("refresh_token", refreshToken)
	if result.Error != nil {
		return response.LoginResponse{}, result.Error
	}
	if result.RowsAffected != 1 {
		return response.LoginResponse{}, gorm.ErrRecordNotFound
	}
	return response.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		Username:     user.Username,
		Email:        user.Email,
	}, nil
}

// @Summary		Log in a user
// @Description	Logs in a user with the provided identity (email or username) and password.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			input	body		request.LoginRequest	true	"Login Request"
// @Success		200		{object}	response.LoginResponse
// @Failure		400		{object}	map[string]any
// @Failure		401		{object}	map[string]any
// @Failure		500		{object}	map[string]any
// @Router			/auth/login [post]
func login(c *fiber.Ctx) error {
	input := new(request.LoginRequest)
	if err := c.BodyParser(input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "Invalid request", "errors": err.Error()})
	}

	identity := input.Identity
	pass := input.Password
	var userModel *model.User
	var err error

	if valid(identity) {
		userModel, err = getUserByEmail(identity)
	} else {
		userModel, err = getUserByUsername(identity)
	}

	if err != nil || userModel == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "Invalid identity or password"})
	}

	if !CheckPasswordHash(pass, userModel.Password) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "Invalid identity or password"})
	}

	session, err := issueSession(database.DB, userModel)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "Invalid identity or password"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": "Failed to create session"})
	}
	return c.JSON(session)
}

// @Summary		Refresh access token
// @Description	Refreshes the access token using a valid refresh token.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			input	body		request.RefreshRequest	true	"Refresh Request"
// @Success		200		{object}	response.RefreshResponse
// @Failure		400		{object}	map[string]any
// @Failure		401		{object}	map[string]any
// @Failure		500		{object}	map[string]any
// @Router			/auth/refresh [post]
func refreshToken(c *fiber.Ctx) error {
	var input request.RefreshRequest
	if err := c.BodyParser(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "Invalid request"})
	}

	db := database.DB
	var user model.User

	// Check if the refresh token is valid in the database
	if err := db.Where("refresh_token = ?", input.RefreshToken).First(&user).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "Invalid refresh token"})
	}

	// Verify the validity of the token
	token, err := jwt.Parse(input.RefreshToken, func(token *jwt.Token) (any, error) {
		return refreshSecret, nil
	})

	if err != nil || !token.Valid {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "Invalid refresh token"})
	}

	// Generate a new access token
	newAccessToken, err := generateToken(user.ID, jwtSecret, time.Minute*15)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"status": "error", "message": "Failed to generate new access token"})
	}

	return c.JSON(response.RefreshResponse{
		AccessToken: newAccessToken,
	})
}

// @Summary		Log out a user
// @Description	Logs out a user by invalidating the refresh token.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			input	body		request.LogoutRequest	true	"Logout Request"
// @Success		200		{object}	map[string]any
// @Failure		400		{object}	map[string]any
// @Failure		401		{object}	map[string]any
// @Router			/auth/logout [post]
func logout(c *fiber.Ctx) error {
	var input request.LogoutRequest
	if err := c.BodyParser(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"status": "error", "message": "Invalid request"})
	}

	if input.RefreshToken == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "Invalid refresh token"})
	}
	result := database.DB.Model(&model.User{}).Where("refresh_token = ?", input.RefreshToken).
		UpdateColumn("refresh_token", "")
	if result.Error != nil {
		return c.SendStatus(fiber.StatusInternalServerError)
	}
	if result.RowsAffected == 0 {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "Invalid refresh token"})
	}

	return c.JSON(fiber.Map{"status": "success", "message": "User logged out"})
}

// @Summary		Get current user
// @Description	Returns the authenticated user's information based on the access token.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Success		200	{object}	response.UserResponse
// @Failure		401	{object}	map[string]any
// @Failure		500	{object}	map[string]any
// @Router			/auth/me [get]
func getCurrentUser(c *fiber.Ctx) error {
	db := database.DB

	user_id := c.Locals("user_id").(string)

	// Récupérer l'utilisateur en base de données
	var user model.User
	if err := db.First(&user, "id = ?", user_id).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"status": "error", "message": "User not found"})
	}

	return c.JSON(authUser(user))
}

func authUser(user model.User) response.UserResponse {
	return response.UserResponse{
		Username:    user.Username,
		Email:       user.Email,
		HasPassword: user.Password != "",
	}
}

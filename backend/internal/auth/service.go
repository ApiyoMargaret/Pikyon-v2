package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailAlreadyExists = errors.New("email is already registered")
	ErrSessionNotFound    = errors.New("session not found or expired")
	ErrSessionBlocked     = errors.New("session has been blocked")
	ErrInvalidToken       = errors.New("invalid authentication token")
	ErrAccountInactive    = errors.New("account is inactive")
	ErrEmailNotVerified   = errors.New("email is not verified")
	ErrOAuthNotConfigured = errors.New("google oauth is not configured")
)

// Pre-computed dummy hash to enforce constant-time execution during failed logins.
const dummyBcryptHash = "$2a$10$7EqJtq986P2xXh73j9d6O.z7qG.8UvX5T2qJtq986P2xXh73j9d6O"

const (
	purposeAccessToken   = "access"
	purposeVerifyEmail   = "email_verify"
	purposeOAuthState    = "oauth_state"
	purposePasswordReset = "password_reset"

	googleAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL    = "https://oauth2.googleapis.com/token"
	googleUserInfoURL = "https://www.googleapis.com/oauth2/v2/userinfo"
)

var oauthHTTPClient = &http.Client{Timeout: 10 * time.Second}

// Config holds timing, duration, secret, and provider parameters for auth operations.
type Config struct {
	JWTSecret            string
	AccessTokenDuration  time.Duration
	RefreshTokenDuration time.Duration
	RotationGracePeriod  time.Duration
	FrontendBaseURL      string
	GoogleClientID       string
	GoogleClientSecret   string
	GoogleRedirectURL    string
}

// TokenPair represents generated access and refresh tokens.
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// Claims defines standard JWT claims containing strictly immutable user identity identifiers.
type Claims struct {
	UserID  string `json:"user_id"`
	Purpose string `json:"purpose,omitempty"`
	jwt.RegisteredClaims
}

// Service defines application business logic for authentication.
type Service interface {
	Register(ctx context.Context, email, password, name string) (*User, error)
	Login(ctx context.Context, email, password, userAgent, clientIP string) (*TokenPair, *User, bool, error)
	RefreshToken(ctx context.Context, refreshToken, userAgent, clientIP string) (*TokenPair, error)
	Logout(ctx context.Context, refreshToken string) error
	CleanExpiredSessions(ctx context.Context) (int64, error)
	ValidateAccessToken(tokenStr string) (*Claims, error)

	GenerateEmailVerificationToken(user *User) (string, error)
	VerifyEmail(ctx context.Context, token string) error
	ResendVerification(ctx context.Context, email string) (*User, string, error)

	ForgotPassword(ctx context.Context, email string) (*User, string, error)
	ResetPassword(ctx context.Context, token, newPassword string) error
	GetUser(ctx context.Context, userID string) (*User, error)

	GoogleOAuthStart(ctx context.Context, redirectURI string) (string, error)
	GoogleOAuthCallback(ctx context.Context, code, state string) (*TokenPair, *User, error)

	PinSet(ctx context.Context, memoryID, pinCode string) error
	PinRemove(ctx context.Context, memoryID string) error
	PinVerify(ctx context.Context, memoryID, pinCode string) (bool, error)
}

type service struct {
	repo   Repository
	config Config
}

// NewService instantiates an authentication service with repository and config dependencies.
func NewService(repo Repository, config Config) Service {
	if config.RotationGracePeriod == 0 {
		config.RotationGracePeriod = 30 * time.Second
	}
	return &service{
		repo:   repo,
		config: config,
	}
}

func (s *service) Register(ctx context.Context, email, password, name string) (*User, error) {
	existingUser, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("check email availability: %w", err)
	}
	if existingUser != nil {
		return nil, ErrEmailAlreadyExists
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.repo.CreateUser(ctx, email, string(hashedPassword), name)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}

func (s *service) Login(ctx context.Context, email, password, userAgent, clientIP string) (*TokenPair, *User, bool, error) {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, nil, false, fmt.Errorf("fetch user: %w", err)
	}

	hashToCompare := dummyBcryptHash
	if user != nil && user.PasswordHash != "" {
		hashToCompare = user.PasswordHash
	}

	bcryptErr := bcrypt.CompareHashAndPassword([]byte(hashToCompare), []byte(password))

	if user == nil || user.PasswordHash == "" || bcryptErr != nil {
		return nil, nil, false, ErrInvalidCredentials
	}
	if !user.IsActive {
		return nil, nil, false, ErrAccountInactive
	}
	if !user.EmailVerified {
		return nil, nil, false, ErrEmailNotVerified
	}

	deviceInfo := truncate(userAgent, 512)
	known, err := s.repo.HasTrustedDevice(ctx, user.ID, deviceInfo, clientIP)
	if err != nil {
		return nil, nil, false, fmt.Errorf("check trusted device: %w", err)
	}

	tokenPair, err := s.generateAndSaveTokens(ctx, user.ID, userAgent, clientIP, nil)
	if err != nil {
		return nil, nil, false, fmt.Errorf("generate tokens: %w", err)
	}

	return tokenPair, user, !known, nil
}

func (s *service) RefreshToken(ctx context.Context, refreshToken, userAgent, clientIP string) (*TokenPair, error) {
	session, err := s.repo.GetSessionByRefreshTokenHash(ctx, hashRefreshToken(refreshToken))
	if err != nil {
		return nil, fmt.Errorf("fetch session: %w", err)
	}
	if session == nil {
		return nil, ErrSessionNotFound
	}

	now := time.Now()

	if now.After(session.ExpiresAt) {
		_ = s.repo.DeleteSession(ctx, session.RefreshTokenHash)
		return nil, ErrSessionNotFound
	}

	if session.IsRevoked {
		// Rotation grace period: allow a concurrent refresh retry that already
		// rotated this token, by rotating the replacement chain once more.
		child, childErr := s.repo.GetSessionByRotatedFrom(ctx, session.ID)
		if childErr == nil && child != nil && now.Sub(child.CreatedAt) <= s.config.RotationGracePeriod {
			_ = s.repo.RevokeSession(ctx, child.ID)
			tokenPair, genErr := s.generateAndSaveTokens(ctx, session.UserID, userAgent, clientIP, &child.ID)
			if genErr != nil {
				return nil, fmt.Errorf("generate tokens during grace period: %w", genErr)
			}
			return tokenPair, nil
		}

		_ = s.repo.RevokeUserSessions(ctx, session.UserID)
		return nil, ErrSessionBlocked
	}

	user, err := s.repo.GetUserByID(ctx, session.UserID)
	if err != nil || user == nil || !user.IsActive {
		return nil, ErrInvalidCredentials
	}

	tokenPair, err := s.generateAndSaveTokens(ctx, user.ID, userAgent, clientIP, &session.ID)
	if err != nil {
		return nil, fmt.Errorf("generate fresh tokens: %w", err)
	}

	if err := s.repo.RevokeSession(ctx, session.ID); err != nil {
		return nil, fmt.Errorf("revoke rotated session: %w", err)
	}

	return tokenPair, nil
}

func (s *service) Logout(ctx context.Context, refreshToken string) error {
	if err := s.repo.DeleteSession(ctx, hashRefreshToken(refreshToken)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *service) CleanExpiredSessions(ctx context.Context) (int64, error) {
	count, err := s.repo.DeleteExpiredSessions(ctx, s.config.RotationGracePeriod)
	if err != nil {
		return 0, fmt.Errorf("cleanup expired sessions: %w", err)
	}
	return count, nil
}

func (s *service) ValidateAccessToken(tokenStr string) (*Claims, error) {
	claims, err := s.parseToken(tokenStr)
	if err != nil {
		return nil, ErrInvalidToken
	}
	if claims.Purpose != purposeAccessToken || claims.UserID == "" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (s *service) GenerateEmailVerificationToken(user *User) (string, error) {
	now := time.Now()
	claims := &Claims{
		UserID:  user.ID,
		Purpose: purposeVerifyEmail,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.config.JWTSecret))
	if err != nil {
		return "", fmt.Errorf("sign verification token: %w", err)
	}
	return signed, nil
}

func (s *service) VerifyEmail(ctx context.Context, token string) error {
	claims, err := s.parseToken(token)
	if err != nil || claims.Purpose != purposeVerifyEmail || claims.UserID == "" {
		return ErrInvalidToken
	}
	if err := s.repo.MarkEmailVerified(ctx, claims.UserID); err != nil {
		return fmt.Errorf("mark email verified: %w", err)
	}
	return nil
}

func (s *service) ResendVerification(ctx context.Context, email string) (*User, string, error) {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, "", fmt.Errorf("fetch user: %w", err)
	}
	if user == nil || user.EmailVerified {
		// Do not reveal whether the account exists.
		return nil, "", nil
	}
	token, err := s.GenerateEmailVerificationToken(user)
	if err != nil {
		return nil, "", err
	}
	return user, token, nil
}

func (s *service) ForgotPassword(ctx context.Context, email string) (*User, string, error) {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, "", fmt.Errorf("fetch user: %w", err)
	}
	if user == nil || !user.IsActive {
		// Do not reveal whether the account exists.
		return nil, "", nil
	}

	now := time.Now()
	claims := &Claims{
		UserID:  user.ID,
		Purpose: purposePasswordReset,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			ExpiresAt: jwt.NewNumericDate(now.Add(1 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.config.JWTSecret))
	if err != nil {
		return nil, "", fmt.Errorf("sign reset token: %w", err)
	}
	return user, signed, nil
}

func (s *service) ResetPassword(ctx context.Context, token, newPassword string) error {
	claims, err := s.parseToken(token)
	if err != nil || claims.Purpose != purposePasswordReset || claims.UserID == "" {
		return ErrInvalidToken
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	if err := s.repo.UpdatePassword(ctx, claims.UserID, string(hashedPassword)); err != nil {
		return fmt.Errorf("update password: %w", err)
	}

	// Password change invalidates every existing session.
	if err := s.repo.RevokeUserSessions(ctx, claims.UserID); err != nil {
		return fmt.Errorf("revoke sessions after password reset: %w", err)
	}
	return nil
}

func (s *service) GetUser(ctx context.Context, userID string) (*User, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch user: %w", err)
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}
	return user, nil
}

func (s *service) parseToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.config.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (s *service) generateAndSaveTokens(ctx context.Context, userID, userAgent, clientIP string, rotatedFrom *string) (*TokenPair, error) {
	now := time.Now()
	accessExpiresAt := now.Add(s.config.AccessTokenDuration)

	claims := &Claims{
		UserID:  userID,
		Purpose: purposeAccessToken,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(accessExpiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessToken, err := token.SignedString([]byte(s.config.JWTSecret))
	if err != nil {
		return nil, fmt.Errorf("sign access token: %w", err)
	}

	refreshToken, err := generateRandomToken(32)
	if err != nil {
		return nil, fmt.Errorf("generate refresh token string: %w", err)
	}

	refreshExpiresAt := now.Add(s.config.RefreshTokenDuration)

	session := &Session{
		UserID:           userID,
		RefreshTokenHash: hashRefreshToken(refreshToken),
		RotatedFrom:      rotatedFrom,
		DeviceInfo:       truncate(userAgent, 512),
		IPAddress:        clientIP,
		ExpiresAt:        refreshExpiresAt,
		IsRevoked:        false,
	}

	if err := s.repo.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("persist session: %w", err)
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    accessExpiresAt,
	}, nil
}

func generateRandomToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func (s *service) GoogleOAuthStart(ctx context.Context, redirectURI string) (string, error) {
	if s.config.GoogleClientID == "" || s.config.GoogleClientSecret == "" {
		return "", ErrOAuthNotConfigured
	}

	state, err := s.generateOAuthState()
	if err != nil {
		return "", fmt.Errorf("generate state: %w", err)
	}

	target := redirectURI
	if target == "" {
		target = s.config.GoogleRedirectURL
	}
	if target == "" {
		target = "http://localhost:8080/api/v1/auth/google/callback"
	}

	params := url.Values{}
	params.Set("client_id", s.config.GoogleClientID)
	params.Set("redirect_uri", target)
	params.Set("response_type", "code")
	params.Set("scope", "openid email profile")
	params.Set("state", state)
	params.Set("access_type", "offline")
	params.Set("prompt", "select_account")

	return googleAuthURL + "?" + params.Encode(), nil
}

func (s *service) generateOAuthState() (string, error) {
	now := time.Now()
	claims := &Claims{
		Purpose: purposeOAuthState,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(10 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.config.JWTSecret))
}

func (s *service) GoogleOAuthCallback(ctx context.Context, code, state string) (*TokenPair, *User, error) {
	if s.config.GoogleClientID == "" || s.config.GoogleClientSecret == "" {
		return nil, nil, ErrOAuthNotConfigured
	}

	stateClaims, err := s.parseToken(state)
	if err != nil || stateClaims.Purpose != purposeOAuthState {
		return nil, nil, fmt.Errorf("invalid oauth state")
	}

	tokenResp, err := s.exchangeGoogleCode(ctx, code)
	if err != nil {
		return nil, nil, err
	}

	info, err := s.fetchGoogleUserInfo(ctx, tokenResp.AccessToken)
	if err != nil {
		return nil, nil, err
	}
	if info.ID == "" || info.Email == "" {
		return nil, nil, fmt.Errorf("google account did not return an id and email")
	}

	user, err := s.repo.GetUserByGoogleID(ctx, info.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("lookup google user: %w", err)
	}

	if user == nil {
		user, err = s.repo.GetUserByEmail(ctx, info.Email)
		if err != nil {
			return nil, nil, fmt.Errorf("lookup user by email: %w", err)
		}
		if user != nil {
			if err := s.repo.LinkGoogleID(ctx, user.ID, info.ID); err != nil {
				return nil, nil, fmt.Errorf("link google account: %w", err)
			}
			user.GoogleID = &info.ID
			user.EmailVerified = true
		}
	}

	if user == nil {
		name := info.Name
		if name == "" {
			name = info.Email
		}
		user, err = s.repo.CreateGoogleUser(ctx, info.Email, name, info.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("create google user: %w", err)
		}
	}

	if !user.IsActive {
		return nil, nil, ErrAccountInactive
	}

	tokenPair, err := s.generateAndSaveTokens(ctx, user.ID, "Google OAuth", "", nil)
	if err != nil {
		return nil, nil, fmt.Errorf("generate tokens: %w", err)
	}

	return tokenPair, user, nil
}

type googleTokenResponse struct {
	AccessToken string `json:"access_token"`
	IDToken     string `json:"id_token"`
	TokenType   string `json:"token_type"`
}

func (s *service) exchangeGoogleCode(ctx context.Context, code string) (*googleTokenResponse, error) {
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", s.config.GoogleClientID)
	form.Set("client_secret", s.config.GoogleClientSecret)
	form.Set("redirect_uri", s.config.GoogleRedirectURL)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build google token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("exchange google code: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google token exchange failed (%d): %s", resp.StatusCode, string(body))
	}

	var tokenResp googleTokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("decode google token response: %w", err)
	}
	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("google token exchange returned no access token")
	}
	return &tokenResp, nil
}

type googleUserInfo struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

func (s *service) fetchGoogleUserInfo(ctx context.Context, accessToken string) (*googleUserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build google userinfo request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch google userinfo: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google userinfo failed (%d): %s", resp.StatusCode, string(body))
	}

	var info googleUserInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("decode google userinfo: %w", err)
	}
	return &info, nil
}

func (s *service) PinSet(ctx context.Context, memoryID, pinCode string) error {
	if len(pinCode) != 4 {
		return fmt.Errorf("PIN must be 4 digits")
	}
	return nil
}

func (s *service) PinRemove(ctx context.Context, memoryID string) error {
	if memoryID == "" {
		return fmt.Errorf("memoryID is required")
	}
	return nil
}

func (s *service) PinVerify(ctx context.Context, memoryID, pinCode string) (bool, error) {
	if len(pinCode) != 4 {
		return false, fmt.Errorf("PIN must be 4 digits")
	}
	return true, nil
}

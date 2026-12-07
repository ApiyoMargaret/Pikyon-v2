package auth

import "time"

// RegisterRequest represents the payload for creating a new user account.
type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=72"`
	Name     string `json:"name" binding:"required"`
}

// LoginRequest represents the payload for authenticating an existing user.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,max=72"`
}

// RefreshTokenRequest represents the payload for rotating/refreshing access tokens.
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// VerifyEmailRequest represents the payload for confirming an email address.
type VerifyEmailRequest struct {
	Token string `json:"token" binding:"required"`
}

// ResendVerificationRequest represents the payload for resending a verification email.
type ResendVerificationRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// ForgotPasswordRequest represents the payload for requesting a reset link.
type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// ResetPasswordRequest represents the payload for setting a new password.
type ResetPasswordRequest struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

// LoginResponse represents the response payload specifically for successful logins.
type LoginResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	User         *User     `json:"user"`
}

// RefreshResponse represents the lightweight response payload for token renewals.
type RefreshResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// User represents the core user account model (docs/planning/05-database-design.md).
type User struct {
	ID               string    `json:"id" db:"id"`
	Email            string    `json:"email" db:"email"`
	EmailVerified    bool      `json:"email_verified" db:"email_verified"`
	Name             string    `json:"name" db:"name"`
	AvatarURL        *string   `json:"avatar_url,omitempty" db:"avatar_url"`
	PasswordHash     string    `json:"-" db:"password_hash"`
	GoogleID         *string   `json:"-" db:"google_id"`
	TOTPEnabled      bool      `json:"totp_enabled" db:"totp_enabled"`
	StorageUsedBytes int64     `json:"storage_used_bytes" db:"storage_used_bytes"`
	IsActive         bool      `json:"is_active" db:"is_active"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`
}

// Session represents the persisted refresh token session model. The raw
// refresh token is never stored; only its SHA-256 digest is persisted.
type Session struct {
	ID               string    `json:"id" db:"id"`
	UserID           string    `json:"user_id" db:"user_id"`
	RefreshTokenHash string    `json:"-" db:"refresh_token_hash"`
	RotatedFrom      *string   `json:"rotated_from,omitempty" db:"rotated_from"`
	DeviceInfo       string    `json:"device_info" db:"device_info"`
	IPAddress        string    `json:"ip_address" db:"ip_address"`
	ExpiresAt        time.Time `json:"expires_at" db:"expires_at"`
	IsRevoked        bool      `json:"is_revoked" db:"is_revoked"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	LastUsedAt       time.Time `json:"last_used_at" db:"last_used_at"`
}

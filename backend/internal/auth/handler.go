package auth

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// EmailSender is the subset of the email service used by auth handlers.
type EmailSender interface {
	SendVerifyEmail(to, name, verificationURL string) error
	SendResetPassword(to, name, resetURL string) error
	SendLoginAlert(to, name, device, ip, loginTime string) error
}

type Handler struct {
	service         Service
	emailSender     EmailSender
	frontendBaseURL string
	development     bool
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// WithEmail attaches the transactional email sender used for verification.
func (h *Handler) WithEmail(sender EmailSender, frontendBaseURL string) *Handler {
	h.emailSender = sender
	h.frontendBaseURL = frontendBaseURL
	return h
}

// WithEnvironment enables development-only diagnostics (e.g. logging links
// when the mail provider is unavailable).
func (h *Handler) WithEnvironment(env string) *Handler {
	h.development = env == "" || env == "development"
	return h
}

// RegisterRoutes registers public and protected authentication routes.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	auth := router.Group("/auth")
	{
		// Google OAuth
		auth.GET("/google", h.GoogleOAuthStart)
		auth.GET("/google/start", h.GoogleOAuthStart)
		auth.GET("/google/callback", h.GoogleOAuthCallback)

		// Registration and login
		auth.POST("/register", h.Register)
		auth.POST("/login", h.Login)

		// Email verification
		auth.POST("/verify-email", h.VerifyEmail)
		auth.POST("/resend-verification", h.ResendVerification)

		// Password reset
		auth.POST("/forgot-password", h.ForgotPassword)
		auth.POST("/reset-password", h.ResetPassword)

		// Token refresh
		auth.POST("/refresh", h.RefreshToken)
	}

	// Protect logout endpoint to ensure only authenticated users can delete sessions
	protectedAuth := router.Group("/auth")
	protectedAuth.Use(authMiddleware)
	{
		protectedAuth.POST("/logout", h.Logout)
		protectedAuth.GET("/me", h.Me)
	}
}

func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload or missing required fields"})
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !emailDomainAcceptsMail(req.Email) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "This email domain can't receive mail. Please check the address for typos (for example, gmail.om vs gmail.com).",
		})
		return
	}

	user, err := h.service.Register(c.Request.Context(), req.Email, req.Password, req.Name)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyExists) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to register user"})
		return
	}

	sent := h.sendVerificationEmail(user)
	if sent {
		c.Header("X-Verification-Email-Sent", "true")
	} else {
		c.Header("X-Verification-Email-Sent", "false")
	}

	c.JSON(http.StatusCreated, user)
}

// emailDomainAcceptsMail reports whether the address's domain can receive
// mail. A typo such as "gmail.om" has no MX record and would otherwise be
// accepted by format validation and then silently bounce at the provider.
// DNS failures other than a definitive "not found" are treated as acceptable
// so a transient resolver problem never blocks signup.
func emailDomainAcceptsMail(email string) bool {
	at := strings.LastIndex(email, "@")
	if at < 0 || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	mxs, err := net.DefaultResolver.LookupMX(ctx, domain)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return false
		}
		return true
	}
	for _, mx := range mxs {
		// RFC 7505 "null MX" is a single "." record meaning no mail accepted.
		if strings.TrimSuffix(mx.Host, ".") != "" {
			return true
		}
	}
	return false
}

func (h *Handler) frontendURL(path string) string {
	baseURL := h.frontendBaseURL
	if baseURL == "" {
		baseURL = "http://localhost:5173"
	}
	return baseURL + path
}

// sendLoginAlert notifies the user about a sign-in from an unrecognized
// device/IP. Failures are logged but never block the login.
func (h *Handler) sendLoginAlert(user *User, device, ip string) {
	if device == "" {
		device = "Unknown device"
	}
	if err := h.emailSender.SendLoginAlert(user.Email, user.Name, device, ip, time.Now().UTC().Format(time.RFC1123)); err != nil {
		log.Printf("[Auth] failed to send login alert to %s: %v", user.Email, err)
	}
}

// sendVerificationEmail is best-effort: registration succeeds even if the
// mail provider is temporarily unavailable, and the user can request a resend.
// It reports whether the provider accepted the message.
func (h *Handler) sendVerificationEmail(user *User) bool {
	if h.emailSender == nil || user.EmailVerified {
		return false
	}

	token, err := h.service.GenerateEmailVerificationToken(user)
	if err != nil {
		log.Printf("[Auth] failed to generate verification token for %s: %v", user.Email, err)
		return false
	}

	verificationURL := h.frontendURL("/verify-email?token=" + token)

	if err := h.emailSender.SendVerifyEmail(user.Email, user.Name, verificationURL); err != nil {
		log.Printf("[Auth] failed to send verification email to %s: %v", user.Email, err)
		if h.development {
			log.Printf("[Auth][DEV] verification link for %s: %s", user.Email, verificationURL)
		}
		return false
	}
	return true
}

// VerifyEmail confirms a user's email address using a signed token.
func (h *Handler) VerifyEmail(c *gin.Context) {
	var req VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid verification request"})
		return
	}

	if err := h.service.VerifyEmail(c.Request.Context(), req.Token); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid or expired verification token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "email verified successfully"})
}

// ResendVerification re-sends the verification email. The response is always
// generic to avoid leaking which email addresses are registered.
func (h *Handler) ResendVerification(c *gin.Context) {
	var req ResendVerificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid resend request"})
		return
	}

	user, token, err := h.service.ResendVerification(c.Request.Context(), req.Email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to resend verification email"})
		return
	}

	if user != nil && h.emailSender != nil {
		verificationURL := h.frontendURL("/verify-email?token=" + token)
		if err := h.emailSender.SendVerifyEmail(user.Email, user.Name, verificationURL); err != nil {
			log.Printf("[Auth] failed to resend verification email to %s: %v", user.Email, err)
			if h.development {
				log.Printf("[Auth][DEV] verification link for %s: %s", user.Email, verificationURL)
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "if the account exists, a verification email has been sent"})
}

// ForgotPassword emails a signed password-reset link. The response is always
// generic to avoid leaking which email addresses are registered.
func (h *Handler) ForgotPassword(c *gin.Context) {
	var req ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid forgot password request"})
		return
	}

	user, token, err := h.service.ForgotPassword(c.Request.Context(), req.Email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process password reset request"})
		return
	}

	if user != nil && h.emailSender != nil {
		resetURL := h.frontendURL("/reset-password?token=" + token)
		if err := h.emailSender.SendResetPassword(user.Email, user.Name, resetURL); err != nil {
			log.Printf("[Auth] failed to send password reset email to %s: %v", user.Email, err)
			if h.development {
				log.Printf("[Auth][DEV] password reset link for %s: %s", user.Email, resetURL)
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "if the account exists, a password reset email has been sent"})
}

// ResetPassword consumes a reset token and sets a new password.
func (h *Handler) ResetPassword(c *gin.Context) {
	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Password must be at least 8 characters"})
		return
	}

	if err := h.service.ResetPassword(c.Request.Context(), req.Token, req.Password); err != nil {
		if errors.Is(err, ErrInvalidToken) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid or expired reset token"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to reset password"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "password reset successfully"})
}

// Me returns the authenticated user's profile.
func (h *Handler) Me(c *gin.Context) {
	userID, err := GetAuthUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	user, err := h.service.GetUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	c.JSON(http.StatusOK, user)
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid login credentials format"})
		return
	}

	userAgent := c.GetHeader("User-Agent")
	// Note: Engine.SetTrustedProxies() must be configured at router setup to prevent header spoofing
	clientIP := c.ClientIP()

	tokens, user, newDevice, err := h.service.Login(c.Request.Context(), req.Email, req.Password, userAgent, clientIP)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		case errors.Is(err, ErrAccountInactive):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case errors.Is(err, ErrEmailNotVerified):
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Please verify your email before signing in",
				"code":  "email_not_verified",
			})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to authenticate user"})
		}
		return
	}

	// Best-effort alert only when this login came from a new device/IP.
	if newDevice && h.emailSender != nil {
		h.sendLoginAlert(user, userAgent, clientIP)
	}

	resp := LoginResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    tokens.ExpiresAt,
		User:         user,
	}

	c.JSON(http.StatusOK, resp)
}

func (h *Handler) RefreshToken(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid token refresh request"})
		return
	}

	userAgent := c.GetHeader("User-Agent")
	// Note: Engine.SetTrustedProxies() must be configured at router setup to prevent header spoofing
	clientIP := c.ClientIP()

	tokens, err := h.service.RefreshToken(c.Request.Context(), req.RefreshToken, userAgent, clientIP)
	if err != nil {
		switch {
		case errors.Is(err, ErrSessionNotFound), errors.Is(err, ErrInvalidCredentials):
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		case errors.Is(err, ErrSessionBlocked):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to refresh token"})
		}
		return
	}

	resp := RefreshResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    tokens.ExpiresAt,
	}

	c.JSON(http.StatusOK, resp)
}

func (h *Handler) Logout(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid logout request payload"})
		return
	}

	if err := h.service.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to logout session"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "successfully logged out"})
}

// PinSetRequest is the payload for setting a memory PIN.
type PinSetRequest struct {
	MemoryID string `json:"memory_id" binding:"required,uuid"`
	PinCode  string `json:"pin_code" binding:"required,min=4,max=4"`
}

// PinVerifyRequest is the payload for verifying a memory PIN.
type PinVerifyRequest struct {
	MemoryID string `json:"memory_id" binding:"required,uuid"`
	PinCode  string `json:"pin_code" binding:"required,min=4,max=4"`
}

// PinRemoveRequest is the payload for removing a memory PIN.
type PinRemoveRequest struct {
	MemoryID string `json:"memory_id" binding:"required,uuid"`
}

// PinRemoveResponse is the response for PIN removal.
type PinRemoveResponse struct {
	Success bool `json:"success"`
}

// PinRemove removes a 4-digit PIN from a memory.
func (h *Handler) PinRemove(c *gin.Context) {
	var req PinRemoveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid PIN removal request"})
		return
	}

	if err := h.service.PinRemove(c.Request.Context(), req.MemoryID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove PIN: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, PinRemoveResponse{Success: true})
}

func (h *Handler) GoogleOAuthStart(c *gin.Context) {
	redirectURI := c.Query("redirect_uri")

	authURL, err := h.service.GoogleOAuthStart(c.Request.Context(), redirectURI)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, ErrOAuthNotConfigured) {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{"error": "Failed to initiate Google OAuth: " + err.Error()})
		return
	}

	c.Redirect(http.StatusTemporaryRedirect, authURL)
}

func (h *Handler) GoogleOAuthCallback(c *gin.Context) {
	exchangeCode := c.Query("code")
	frontend := h.frontendBaseURL
	if frontend == "" {
		frontend = "http://localhost:5173"
	}

	if exchangeCode == "" {
		c.Redirect(http.StatusFound, frontend+"/login?error="+url.QueryEscape("Google did not return an authorization code"))
		return
	}

	tokens, _, err := h.service.GoogleOAuthCallback(c.Request.Context(), exchangeCode, c.Query("state"))
	if err != nil {
		c.Redirect(http.StatusFound, frontend+"/login?error="+url.QueryEscape(err.Error()))
		return
	}

	// Tokens are placed in the URL fragment so they are never sent to a server
	// or written to access logs. The SPA consumes and clears the fragment.
	fragment := url.Values{}
	fragment.Set("access_token", tokens.AccessToken)
	fragment.Set("refresh_token", tokens.RefreshToken)
	fragment.Set("expires_at", tokens.ExpiresAt.Format(time.RFC3339))

	c.Redirect(http.StatusFound, frontend+"/auth/callback#"+fragment.Encode())
}

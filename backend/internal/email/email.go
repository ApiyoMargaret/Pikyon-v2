package email

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/smtp"
	"text/template"
	"time"
)

//go:embed templates/*.html
var templateFS embed.FS

// Config holds Brevo delivery settings. When APIKey is set, the HTTP API is
// used (preferred); otherwise SMTP is used as a fallback.
type Config struct {
	APIKey   string
	From     string
	FromName string

	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
}

// SMTPConfig is kept for backwards compatibility with existing call sites.
type SMTPConfig struct {
	Host     string
	Port     string
	Username string
	Password string
}

// EmailService handles sending transactional emails via Brevo.
type EmailService struct {
	config Config
}

func NewEmailService(config Config) *EmailService {
	return &EmailService{config: config}
}

// NewSMTPEmailService builds a service from SMTP-only settings.
func NewSMTPEmailService(config SMTPConfig) *EmailService {
	return &EmailService{config: Config{
		SMTPHost:     config.Host,
		SMTPPort:     config.Port,
		SMTPUsername: config.Username,
		SMTPPassword: config.Password,
		From:         config.Username,
	}}
}

type brevoSendRequest struct {
	Sender      brevoContact   `json:"sender"`
	To          []brevoContact `json:"to"`
	Subject     string         `json:"subject"`
	HTMLContent string         `json:"htmlContent"`
}

type brevoContact struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

func (s *EmailService) render(templateName string, data interface{}) (string, error) {
	tmpl, err := template.ParseFS(templateFS, templateName)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", templateName, err)
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, data); err != nil {
		return "", fmt.Errorf("render template %s: %w", templateName, err)
	}
	return body.String(), nil
}

func (s *EmailService) sendEmail(to, subject, templateName string, data interface{}) error {
	html, err := s.render(templateName, data)
	if err != nil {
		return err
	}

	if s.config.APIKey != "" {
		return s.sendViaAPI(to, subject, html)
	}
	return s.sendViaSMTP(to, subject, html)
}

func (s *EmailService) senderAddress() string {
	if s.config.From != "" {
		return s.config.From
	}
	return s.config.SMTPUsername
}

func (s *EmailService) sendViaAPI(to, subject, html string) error {
	payload := brevoSendRequest{
		Sender: brevoContact{
			Email: s.senderAddress(),
			Name:  s.config.FromName,
		},
		To:          []brevoContact{{Email: to}},
		Subject:     subject,
		HTMLContent: html,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode brevo payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, "https://api.brevo.com/v3/smtp/email", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build brevo request: %w", err)
	}
	req.Header.Set("api-key", s.config.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send brevo email: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return fmt.Errorf("brevo api rejected email (%d): %s", resp.StatusCode, buf.String())
	}
	return nil
}

func (s *EmailService) sendViaSMTP(to, subject, html string) error {
	if s.config.SMTPHost == "" {
		return fmt.Errorf("no email transport configured: set BREVO_API_KEY or BREVO_SMTP_* variables")
	}

	from := s.senderAddress()
	fromHeader := from
	if s.config.FromName != "" {
		fromHeader = fmt.Sprintf("%s <%s>", s.config.FromName, from)
	}

	message := "From: " + fromHeader + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=UTF-8\r\n" +
		"\r\n" + html

	addr := s.config.SMTPHost + ":" + s.config.SMTPPort
	auth := smtp.PlainAuth("", s.config.SMTPUsername, s.config.SMTPPassword, s.config.SMTPHost)
	return smtp.SendMail(addr, auth, from, []string{to}, []byte(message))
}

// SendVerifyEmail sends the email verification template.
func (s *EmailService) SendVerifyEmail(to string, name string, verificationURL string) error {
	data := map[string]interface{}{
		"name":            name,
		"verificationURL": verificationURL,
		"currentYear":     time.Now().Year(),
	}

	return s.sendEmail(to, "Verify your email", "templates/verify-email.html", data)
}

// SendResetPassword sends the reset password template.
func (s *EmailService) SendResetPassword(to string, name string, resetURL string) error {
	data := map[string]interface{}{
		"name":        name,
		"resetURL":    resetURL,
		"currentYear": time.Now().Year(),
	}

	return s.sendEmail(to, "Reset your password", "templates/reset-password.html", data)
}

// SendLoginAlert notifies a user about a sign-in from a new device or IP.
func (s *EmailService) SendLoginAlert(to, name, device, ip, loginTime string) error {
	data := map[string]interface{}{
		"name":        name,
		"device":      device,
		"ipAddress":   ip,
		"loginTime":   loginTime,
		"currentYear": time.Now().Year(),
	}

	return s.sendEmail(to, "New sign-in to your Pikyon account", "templates/login-alert.html", data)
}

// SendWelcome sends the welcome email template.
func (s *EmailService) SendWelcome(to string, name string, loginURL string) error {
	data := map[string]interface{}{
		"name":        name,
		"loginURL":    loginURL,
		"currentYear": time.Now().Year(),
	}

	return s.sendEmail(to, "Welcome to Pikyon!", "templates/welcome.html", data)
}

// SendShareMemory sends the share memory email template.
func (s *EmailService) SendShareMemory(to string, name string, memoryTitle string, memoryID string) error {
	data := map[string]interface{}{
		"name":        name,
		"memoryTitle": memoryTitle,
		"memoryID":    memoryID,
		"currentYear": time.Now().Year(),
	}

	return s.sendEmail(to, "You've been shared a memory", "templates/share-memory.html", data)
}

// SendMemoryViewed sends the memory viewed email template.
func (s *EmailService) SendMemoryViewed(to string, name string, memoryTitle string, memoryID string) error {
	data := map[string]interface{}{
		"name":        name,
		"memoryTitle": memoryTitle,
		"memoryID":    memoryID,
		"currentYear": time.Now().Year(),
	}

	return s.sendEmail(to, "Someone viewed your memory", "templates/memory-viewed.html", data)
}

// SendReactionReceived sends the reaction received email template.
func (s *EmailService) SendReactionReceived(to string, name string, reactingUser string, reactionType string, targetUser string) error {
	data := map[string]interface{}{
		"name":         name,
		"reactingUser": reactingUser,
		"reactionType": reactionType,
		"targetUser":   targetUser,
		"currentYear":  time.Now().Year(),
	}

	return s.sendEmail(to, "You received a reaction!", "templates/reaction-received.html", data)
}

// SendStorageWarning sends the storage warning email template.
func (s *EmailService) SendStorageWarning(to string, name string, used int64, quota int64, percent int, deleteOption bool) error {
	data := map[string]interface{}{
		"name":         name,
		"used":         used,
		"quota":        quota,
		"percent":      percent,
		"deleteOption": deleteOption,
		"currentYear":  time.Now().Year(),
	}

	return s.sendEmail(to, "Storage warning - Pikyon", "templates/storage-warning.html", data)
}

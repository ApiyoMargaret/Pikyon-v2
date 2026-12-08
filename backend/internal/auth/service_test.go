package auth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"golang.org/x/crypto/bcrypt"
)

// MockRepository is a mock implementation of the Repository interface for unit tests.
type MockRepository struct {
	mock.Mock
}

func (m *MockRepository) CreateUser(ctx context.Context, email, passwordHash, name string) (*User, error) {
	args := m.Called(ctx, email, passwordHash, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*User), args.Error(1)
}

func (m *MockRepository) CreateGoogleUser(ctx context.Context, email, name, googleID string) (*User, error) {
	args := m.Called(ctx, email, name, googleID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*User), args.Error(1)
}

func (m *MockRepository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*User), args.Error(1)
}

func (m *MockRepository) GetUserByID(ctx context.Context, id string) (*User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*User), args.Error(1)
}

func (m *MockRepository) GetUserByGoogleID(ctx context.Context, googleID string) (*User, error) {
	args := m.Called(ctx, googleID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*User), args.Error(1)
}

func (m *MockRepository) LinkGoogleID(ctx context.Context, userID, googleID string) error {
	args := m.Called(ctx, userID, googleID)
	return args.Error(0)
}

func (m *MockRepository) MarkEmailVerified(ctx context.Context, userID string) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

func (m *MockRepository) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	args := m.Called(ctx, userID, passwordHash)
	return args.Error(0)
}

func (m *MockRepository) CreateSession(ctx context.Context, session *Session) error {
	args := m.Called(ctx, session)
	return args.Error(0)
}

func (m *MockRepository) GetSessionByRefreshTokenHash(ctx context.Context, hash string) (*Session, error) {
	args := m.Called(ctx, hash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Session), args.Error(1)
}

func (m *MockRepository) GetSessionByRotatedFrom(ctx context.Context, sessionID string) (*Session, error) {
	args := m.Called(ctx, sessionID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Session), args.Error(1)
}

func (m *MockRepository) RevokeSession(ctx context.Context, sessionID string) error {
	args := m.Called(ctx, sessionID)
	return args.Error(0)
}

func (m *MockRepository) RevokeUserSessions(ctx context.Context, userID string) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

func (m *MockRepository) DeleteSession(ctx context.Context, refreshTokenHash string) error {
	args := m.Called(ctx, refreshTokenHash)
	return args.Error(0)
}

func (m *MockRepository) DeleteExpiredSessions(ctx context.Context, gracePeriod time.Duration) (int64, error) {
	args := m.Called(ctx, gracePeriod)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockRepository) HasTrustedDevice(ctx context.Context, userID, deviceInfo, ipAddress string) (bool, error) {
	args := m.Called(ctx, userID, deviceInfo, ipAddress)
	return args.Bool(0), args.Error(1)
}

// setupTestService builds a service with deterministic test configuration.
func setupTestService(mockRepo *MockRepository) Service {
	cfg := Config{
		JWTSecret:            "test-secret-key-32-bytes-minimum!!",
		AccessTokenDuration:  15 * time.Minute,
		RefreshTokenDuration: 7 * 24 * time.Hour,
		RotationGracePeriod:  30 * time.Second,
	}
	return NewService(mockRepo, cfg)
}

func TestRegister_Success(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	email := "test@example.com"
	password := "SecurePassword123"
	name := "Margaret Apiyo"

	mockRepo.On("GetUserByEmail", ctx, email).Return((*User)(nil), nil)
	mockRepo.On("CreateUser", ctx, email, mock.AnythingOfType("string"), name).
		Return(&User{
			ID:        "user-uuid-123",
			Email:     email,
			Name:      name,
			IsActive:  true,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}, nil)

	user, err := svc.Register(ctx, email, password, name)

	assert.NoError(t, err)
	assert.NotNil(t, user)
	assert.Equal(t, email, user.Email)
	assert.Equal(t, name, user.Name)
	mockRepo.AssertExpectations(t)
}

func TestRegister_DuplicateEmail(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	email := "existing@example.com"

	mockRepo.On("GetUserByEmail", ctx, email).
		Return(&User{ID: "user-1", Email: email}, nil)

	user, err := svc.Register(ctx, email, "Password123", "User One")

	assert.ErrorIs(t, err, ErrEmailAlreadyExists)
	assert.Nil(t, user)
	mockRepo.AssertExpectations(t)
}

func TestLogin_UnknownEmail(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	mockRepo.On("GetUserByEmail", ctx, "nobody@example.com").Return((*User)(nil), nil)

	tokens, user, newDevice, err := svc.Login(ctx, "nobody@example.com", "Password123", "agent", "127.0.0.1")

	assert.ErrorIs(t, err, ErrInvalidCredentials)
	assert.Nil(t, tokens)
	assert.Nil(t, user)
	assert.False(t, newDevice)
	mockRepo.AssertExpectations(t)
}

func TestLogin_NewDeviceFlag_TrueForUnrecognizedDevice(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	hash, err := bcrypt.GenerateFromPassword([]byte("Password123"), bcrypt.DefaultCost)
	assert.NoError(t, err)

	user := &User{
		ID:            "user-uuid-123",
		Email:         "verified@example.com",
		PasswordHash:  string(hash),
		IsActive:      true,
		EmailVerified: true,
	}
	mockRepo.On("GetUserByEmail", ctx, user.Email).Return(user, nil)
	mockRepo.On("HasTrustedDevice", ctx, user.ID, "agent", "127.0.0.1").Return(false, nil)
	mockRepo.On("CreateSession", ctx, mock.AnythingOfType("*auth.Session")).Return(nil)

	tokens, gotUser, newDevice, err := svc.Login(ctx, user.Email, "Password123", "agent", "127.0.0.1")

	assert.NoError(t, err)
	assert.NotNil(t, tokens)
	assert.Equal(t, user.ID, gotUser.ID)
	assert.True(t, newDevice, "an unrecognized device should raise a login alert")
	mockRepo.AssertExpectations(t)
}

func TestLogin_KnownDevice_NoAlert(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	hash, err := bcrypt.GenerateFromPassword([]byte("Password123"), bcrypt.DefaultCost)
	assert.NoError(t, err)

	user := &User{
		ID:            "user-uuid-123",
		Email:         "verified@example.com",
		PasswordHash:  string(hash),
		IsActive:      true,
		EmailVerified: true,
	}
	mockRepo.On("GetUserByEmail", ctx, user.Email).Return(user, nil)
	mockRepo.On("HasTrustedDevice", ctx, user.ID, "agent", "127.0.0.1").Return(true, nil)
	mockRepo.On("CreateSession", ctx, mock.AnythingOfType("*auth.Session")).Return(nil)

	tokens, gotUser, newDevice, err := svc.Login(ctx, user.Email, "Password123", "agent", "127.0.0.1")

	assert.NoError(t, err)
	assert.NotNil(t, tokens)
	assert.Equal(t, user.ID, gotUser.ID)
	assert.False(t, newDevice, "a known device must not raise a login alert")
	mockRepo.AssertExpectations(t)
}

func TestLogin_UnverifiedEmail_Rejected(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	hash, err := bcrypt.GenerateFromPassword([]byte("Password123"), bcrypt.DefaultCost)
	assert.NoError(t, err)

	user := &User{
		ID:            "user-uuid-123",
		Email:         "unverified@example.com",
		PasswordHash:  string(hash),
		IsActive:      true,
		EmailVerified: false,
	}
	mockRepo.On("GetUserByEmail", ctx, user.Email).Return(user, nil)

	tokens, gotUser, newDevice, err := svc.Login(ctx, user.Email, "Password123", "agent", "127.0.0.1")

	assert.ErrorIs(t, err, ErrEmailNotVerified)
	assert.Nil(t, tokens)
	assert.Nil(t, gotUser)
	assert.False(t, newDevice)
	mockRepo.AssertExpectations(t)
}

func TestRefreshToken_Rotation_Success(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	rawToken := "old_refresh_token_123"
	now := time.Now()

	session := &Session{
		ID:               "session-1",
		UserID:           "user-uuid-123",
		RefreshTokenHash: hashRefreshToken(rawToken),
		IsRevoked:        false,
		ExpiresAt:        now.Add(24 * time.Hour),
		CreatedAt:        now,
	}

	mockRepo.On("GetSessionByRefreshTokenHash", ctx, hashRefreshToken(rawToken)).Return(session, nil)
	mockRepo.On("GetUserByID", ctx, session.UserID).
		Return(&User{ID: session.UserID, IsActive: true}, nil)
	mockRepo.On("CreateSession", ctx, mock.AnythingOfType("*auth.Session")).Return(nil)
	mockRepo.On("RevokeSession", ctx, session.ID).Return(nil)

	tokens, err := svc.RefreshToken(ctx, rawToken, "TestAgent", "127.0.0.1")

	assert.NoError(t, err)
	assert.NotNil(t, tokens)
	assert.NotEmpty(t, tokens.RefreshToken)
	assert.NotEqual(t, rawToken, tokens.RefreshToken)
	mockRepo.AssertExpectations(t)
}

func TestRefreshToken_Rotation_InGracePeriod(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	oldToken := "old_refresh_token_123"
	now := time.Now()

	session := &Session{
		ID:               "session-1",
		UserID:           "user-uuid-123",
		RefreshTokenHash: hashRefreshToken(oldToken),
		IsRevoked:        true,
		ExpiresAt:        now.Add(24 * time.Hour),
		CreatedAt:        now,
	}
	child := &Session{
		ID:               "session-2",
		UserID:           session.UserID,
		RefreshTokenHash: hashRefreshToken("child"),
		IsRevoked:        false,
		ExpiresAt:        now.Add(24 * time.Hour),
		CreatedAt:        now.Add(-5 * time.Second), // rotated 5s ago (within 30s grace)
	}

	mockRepo.On("GetSessionByRefreshTokenHash", ctx, hashRefreshToken(oldToken)).Return(session, nil)
	mockRepo.On("GetSessionByRotatedFrom", ctx, session.ID).Return(child, nil)
	mockRepo.On("RevokeSession", ctx, child.ID).Return(nil)
	mockRepo.On("CreateSession", ctx, mock.AnythingOfType("*auth.Session")).Return(nil)

	tokens, err := svc.RefreshToken(ctx, oldToken, "TestAgent", "127.0.0.1")

	assert.NoError(t, err)
	assert.NotNil(t, tokens)
	assert.NotEmpty(t, tokens.RefreshToken)
	mockRepo.AssertExpectations(t)
}

func TestRefreshToken_ReuseDetection_RevokesUser(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	oldToken := "compromised_token"
	userID := "user-uuid-123"
	now := time.Now()

	session := &Session{
		ID:               "session-1",
		UserID:           userID,
		RefreshTokenHash: hashRefreshToken(oldToken),
		IsRevoked:        true,
		ExpiresAt:        now.Add(24 * time.Hour),
		CreatedAt:        now.Add(-10 * time.Minute),
	}

	mockRepo.On("GetSessionByRefreshTokenHash", ctx, hashRefreshToken(oldToken)).Return(session, nil)
	mockRepo.On("GetSessionByRotatedFrom", ctx, session.ID).Return((*Session)(nil), nil)
	mockRepo.On("RevokeUserSessions", ctx, userID).Return(nil)

	tokens, err := svc.RefreshToken(ctx, oldToken, "AttackerAgent", "192.168.1.1")

	assert.ErrorIs(t, err, ErrSessionBlocked)
	assert.Nil(t, tokens)
	mockRepo.AssertExpectations(t)
}

func TestVerifyEmail_Success(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	user := &User{ID: "user-uuid-123", Email: "test@example.com", Name: "Test"}
	token, err := svc.GenerateEmailVerificationToken(user)
	assert.NoError(t, err)

	mockRepo.On("MarkEmailVerified", ctx, user.ID).Return(nil)

	assert.NoError(t, svc.VerifyEmail(ctx, token))
	mockRepo.AssertExpectations(t)
}

func TestValidateAccessToken_RejectsVerificationToken(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)

	user := &User{ID: "user-uuid-123", Email: "test@example.com"}
	token, err := svc.GenerateEmailVerificationToken(user)
	assert.NoError(t, err)

	_, err = svc.ValidateAccessToken(token)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestResetPassword_Success(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	existing := &User{ID: "user-uuid-123", Email: "test@example.com", Name: "Test", IsActive: true}
	mockRepo.On("GetUserByEmail", ctx, existing.Email).Return(existing, nil)

	user, token, err := svc.ForgotPassword(ctx, existing.Email)
	assert.NoError(t, err)
	assert.NotNil(t, user)
	assert.NotEmpty(t, token)

	mockRepo.On("UpdatePassword", ctx, existing.ID, mock.AnythingOfType("string")).Return(nil)
	mockRepo.On("RevokeUserSessions", ctx, existing.ID).Return(nil)

	assert.NoError(t, svc.ResetPassword(ctx, token, "NewPassword123"))
	mockRepo.AssertExpectations(t)
}

func TestForgotPassword_UnknownEmail_DoesNotLeak(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	mockRepo.On("GetUserByEmail", ctx, "missing@example.com").Return((*User)(nil), nil)

	user, token, err := svc.ForgotPassword(ctx, "missing@example.com")
	assert.NoError(t, err)
	assert.Nil(t, user)
	assert.Empty(t, token)
	mockRepo.AssertExpectations(t)
}

func TestCleanExpiredSessions(t *testing.T) {
	mockRepo := new(MockRepository)
	svc := setupTestService(mockRepo)
	ctx := context.Background()

	gracePeriod := 30 * time.Second
	mockRepo.On("DeleteExpiredSessions", ctx, gracePeriod).Return(int64(5), nil)

	deletedCount, err := svc.CleanExpiredSessions(ctx)

	assert.NoError(t, err)
	assert.Equal(t, int64(5), deletedCount)
	mockRepo.AssertExpectations(t)
}

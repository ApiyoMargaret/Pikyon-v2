package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Repository interface {
	CreateUser(ctx context.Context, email, passwordHash, name string) (*User, error)
	CreateGoogleUser(ctx context.Context, email, name, googleID string) (*User, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id string) (*User, error)
	GetUserByGoogleID(ctx context.Context, googleID string) (*User, error)
	LinkGoogleID(ctx context.Context, userID, googleID string) error
	MarkEmailVerified(ctx context.Context, userID string) error
	UpdatePassword(ctx context.Context, userID, passwordHash string) error

	CreateSession(ctx context.Context, session *Session) error
	GetSessionByRefreshTokenHash(ctx context.Context, hash string) (*Session, error)
	GetSessionByRotatedFrom(ctx context.Context, sessionID string) (*Session, error)
	RevokeSession(ctx context.Context, sessionID string) error
	RevokeUserSessions(ctx context.Context, userID string) error
	DeleteSession(ctx context.Context, refreshTokenHash string) error
	DeleteExpiredSessions(ctx context.Context, gracePeriod time.Duration) (int64, error)
	HasTrustedDevice(ctx context.Context, userID, deviceInfo, ipAddress string) (bool, error)
}

type postgresRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return &postgresRepository{db: db}
}

const userColumns = `
	id, email, email_verified, name, avatar_url, password_hash, google_id,
	totp_enabled, storage_used_bytes, is_active, created_at, updated_at
`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var (
		user      User
		avatarURL sql.NullString
		password  sql.NullString
		googleID  sql.NullString
	)
	err := row.Scan(
		&user.ID,
		&user.Email,
		&user.EmailVerified,
		&user.Name,
		&avatarURL,
		&password,
		&googleID,
		&user.TOTPEnabled,
		&user.StorageUsedBytes,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if avatarURL.Valid {
		user.AvatarURL = &avatarURL.String
	}
	if password.Valid {
		user.PasswordHash = password.String
	}
	if googleID.Valid {
		user.GoogleID = &googleID.String
	}
	return &user, nil
}

func nullIfEmpty(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func (r *postgresRepository) CreateUser(ctx context.Context, email, passwordHash, name string) (*User, error) {
	query := `
		INSERT INTO users (email, password_hash, name)
		VALUES ($1, $2, $3)
		RETURNING ` + userColumns

	user, err := scanUser(r.db.QueryRowContext(ctx, query, email, passwordHash, name))
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	return user, nil
}

func (r *postgresRepository) CreateGoogleUser(ctx context.Context, email, name, googleID string) (*User, error) {
	query := `
		INSERT INTO users (email, name, google_id, email_verified)
		VALUES ($1, $2, $3, TRUE)
		RETURNING ` + userColumns

	user, err := scanUser(r.db.QueryRowContext(ctx, query, email, name, googleID))
	if err != nil {
		return nil, fmt.Errorf("failed to create google user: %w", err)
	}
	return user, nil
}

func (r *postgresRepository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE email = $1`

	user, err := scanUser(r.db.QueryRowContext(ctx, query, email))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}
	return user, nil
}

func (r *postgresRepository) GetUserByID(ctx context.Context, id string) (*User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE id = $1`

	user, err := scanUser(r.db.QueryRowContext(ctx, query, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user by id: %w", err)
	}
	return user, nil
}

func (r *postgresRepository) GetUserByGoogleID(ctx context.Context, googleID string) (*User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE google_id = $1`

	user, err := scanUser(r.db.QueryRowContext(ctx, query, googleID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user by google id: %w", err)
	}
	return user, nil
}

func (r *postgresRepository) LinkGoogleID(ctx context.Context, userID, googleID string) error {
	query := `
		UPDATE users
		SET google_id = $1, email_verified = TRUE, updated_at = NOW()
		WHERE id = $2
	`
	if _, err := r.db.ExecContext(ctx, query, googleID, userID); err != nil {
		return fmt.Errorf("failed to link google id: %w", err)
	}
	return nil
}

func (r *postgresRepository) MarkEmailVerified(ctx context.Context, userID string) error {
	query := `
		UPDATE users
		SET email_verified = TRUE, updated_at = NOW()
		WHERE id = $1
	`
	if _, err := r.db.ExecContext(ctx, query, userID); err != nil {
		return fmt.Errorf("failed to mark email verified: %w", err)
	}
	return nil
}

func (r *postgresRepository) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	query := `
		UPDATE users
		SET password_hash = $1, password_changed_at = NOW(), updated_at = NOW()
		WHERE id = $2
	`
	if _, err := r.db.ExecContext(ctx, query, passwordHash, userID); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	return nil
}

func (r *postgresRepository) CreateSession(ctx context.Context, session *Session) error {
	query := `
		INSERT INTO sessions (user_id, refresh_token_hash, rotated_from, device_info, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, last_used_at
	`
	err := r.db.QueryRowContext(
		ctx,
		query,
		session.UserID,
		session.RefreshTokenHash,
		session.RotatedFrom,
		nullIfEmpty(session.DeviceInfo),
		nullIfEmpty(session.IPAddress),
		session.ExpiresAt,
	).Scan(&session.ID, &session.CreatedAt, &session.LastUsedAt)
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}
	return nil
}

const sessionColumns = `
	id, user_id, refresh_token_hash, rotated_from, device_info, ip_address,
	expires_at, is_revoked, created_at, last_used_at
`

func scanSession(row interface{ Scan(...any) error }) (*Session, error) {
	var (
		session     Session
		rotatedFrom sql.NullString
		deviceInfo  sql.NullString
		ipAddress   sql.NullString
	)
	err := row.Scan(
		&session.ID,
		&session.UserID,
		&session.RefreshTokenHash,
		&rotatedFrom,
		&deviceInfo,
		&ipAddress,
		&session.ExpiresAt,
		&session.IsRevoked,
		&session.CreatedAt,
		&session.LastUsedAt,
	)
	if err != nil {
		return nil, err
	}
	if rotatedFrom.Valid {
		session.RotatedFrom = &rotatedFrom.String
	}
	if deviceInfo.Valid {
		session.DeviceInfo = deviceInfo.String
	}
	if ipAddress.Valid {
		session.IPAddress = ipAddress.String
	}
	return &session, nil
}

func (r *postgresRepository) GetSessionByRefreshTokenHash(ctx context.Context, hash string) (*Session, error) {
	query := `SELECT ` + sessionColumns + ` FROM sessions WHERE refresh_token_hash = $1`

	session, err := scanSession(r.db.QueryRowContext(ctx, query, hash))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get session by refresh token: %w", err)
	}
	return session, nil
}

func (r *postgresRepository) GetSessionByRotatedFrom(ctx context.Context, sessionID string) (*Session, error) {
	query := `
		SELECT ` + sessionColumns + `
		FROM sessions
		WHERE rotated_from = $1 AND is_revoked = FALSE AND expires_at > NOW()
		ORDER BY created_at DESC
		LIMIT 1
	`

	session, err := scanSession(r.db.QueryRowContext(ctx, query, sessionID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get replacement session: %w", err)
	}
	return session, nil
}

func (r *postgresRepository) RevokeSession(ctx context.Context, sessionID string) error {
	query := `UPDATE sessions SET is_revoked = TRUE, last_used_at = NOW() WHERE id = $1`
	if _, err := r.db.ExecContext(ctx, query, sessionID); err != nil {
		return fmt.Errorf("failed to revoke session: %w", err)
	}
	return nil
}

func (r *postgresRepository) RevokeUserSessions(ctx context.Context, userID string) error {
	query := `UPDATE sessions SET is_revoked = TRUE, last_used_at = NOW() WHERE user_id = $1`
	if _, err := r.db.ExecContext(ctx, query, userID); err != nil {
		return fmt.Errorf("failed to revoke user sessions: %w", err)
	}
	return nil
}

func (r *postgresRepository) HasTrustedDevice(ctx context.Context, userID, deviceInfo, ipAddress string) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM sessions
			WHERE user_id = $1
			  AND is_revoked = FALSE
			  AND expires_at > NOW()
			  AND (
				($2 <> '' AND device_info = $2)
				OR ($3 <> '' AND ip_address::text = $3)
			  )
		)
	`
	var exists bool
	if err := r.db.QueryRowContext(ctx, query, userID, deviceInfo, ipAddress).Scan(&exists); err != nil {
		return false, fmt.Errorf("failed to check trusted device: %w", err)
	}
	return exists, nil
}

func (r *postgresRepository) DeleteSession(ctx context.Context, refreshTokenHash string) error {
	query := `DELETE FROM sessions WHERE refresh_token_hash = $1`
	if _, err := r.db.ExecContext(ctx, query, refreshTokenHash); err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}
	return nil
}

func (r *postgresRepository) DeleteExpiredSessions(ctx context.Context, gracePeriod time.Duration) (int64, error) {
	// Keep recently expired sessions around for the rotation grace period so
	// a concurrent refresh retry can still be resolved.
	query := `
		DELETE FROM sessions
		WHERE expires_at < NOW() - $1::interval
	`
	intervalStr := fmt.Sprintf("%d seconds", int(gracePeriod.Seconds()))
	res, err := r.db.ExecContext(ctx, query, intervalStr)
	if err != nil {
		return 0, fmt.Errorf("failed to clean up expired sessions: %w", err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return rowsAffected, nil
}

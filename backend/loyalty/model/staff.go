package model

import (
	"context"
	"errors"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// RoleReceiver can receive deliveries and note unknown items, and nothing else.
const RoleReceiver = "receiver"

const (
	// MaxFailedLogins is how many wrong PINs in a row lock a staff login.
	MaxFailedLogins = 5
	// StaffLockout is how long a locked staff login stays locked.
	StaffLockout = 15 * time.Minute
)

// ErrStaffLocked is returned when a staff login is locked after too many wrong PINs.
var ErrStaffLocked = errors.New("too many wrong PINs; try again in 15 minutes")

// Staff is a person who signs in with a username and PIN to do one kind of work.
type Staff struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	PINHash   string    `json:"-"`
}

// CreateStaff saves a new staff member.
func (s *Staff) CreateStaff(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, `
		INSERT INTO staff (name, username, pin_hash, role)
		VALUES      ($1, $2, $3, $4)
		RETURNING   id, is_active, created_at`,
		s.Name,
		s.Username,
		s.PINHash,
		s.Role,
	).Scan(&s.ID, &s.IsActive, &s.CreatedAt)
}

// ListStaff lists everyone, active first, by name.
func ListStaff(ctx context.Context, db db.DBTX) ([]Staff, error) {
	rows, err := db.Query(ctx, `
		SELECT      id, name, username, role, is_active, created_at
		FROM        staff
		ORDER BY    is_active DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	people := []Staff{}
	for rows.Next() {
		var s Staff
		if err := rows.Scan(&s.ID, &s.Name, &s.Username, &s.Role, &s.IsActive, &s.CreatedAt); err != nil {
			return nil, err
		}
		people = append(people, s)
	}
	return people, rows.Err()
}

// UpdateStaff switches a staff member on or off and can set a new PIN. Switching off or a new PIN ends their sessions.
func (s *Staff) UpdateStaff(ctx context.Context, db db.DBTX, isActive *bool, pinHash *string) error {
	err := db.QueryRow(ctx, `
		UPDATE      staff
		SET         is_active       = COALESCE($2, is_active),
		            pin_hash        = COALESCE($3, pin_hash),
		            failed_logins   = CASE WHEN $3::text IS NULL THEN failed_logins ELSE 0 END,
		            locked_until    = CASE WHEN $3::text IS NULL THEN locked_until END,
		            updated_at      = now()
		WHERE       id              = $1
		RETURNING   name, username, role, is_active, created_at`,
		s.ID,
		isActive,
		pinHash,
	).Scan(&s.Name, &s.Username, &s.Role, &s.IsActive, &s.CreatedAt)
	if err != nil {
		return err
	}
	if !s.IsActive || pinHash != nil {
		_, err = db.Exec(ctx, "DELETE FROM staff_sessions WHERE staff_id = $1", s.ID)
	}
	return err
}

// GetStaffForLogin loads an active staff member by username, locked for the login check.
// It returns ErrStaffLocked while the login is locked.
func (s *Staff) GetStaffForLogin(ctx context.Context, db db.DBTX) error {
	var lockedUntil *time.Time
	err := db.QueryRow(ctx, `
		SELECT      id, name, role, pin_hash, locked_until
		FROM        staff
		WHERE       username    = $1
		    AND     is_active
		FOR UPDATE`,
		s.Username,
	).Scan(&s.ID, &s.Name, &s.Role, &s.PINHash, &lockedUntil)
	if err != nil {
		return err
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		return ErrStaffLocked
	}
	return nil
}

// RecordLogin resets the wrong-PIN count after a good PIN, or adds one and locks the login at the limit.
func (s *Staff) RecordLogin(ctx context.Context, db db.DBTX, ok bool) error {
	if ok {
		_, err := db.Exec(ctx, "UPDATE staff SET failed_logins = 0, locked_until = NULL WHERE id = $1", s.ID)
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE  staff
		SET     failed_logins   = CASE WHEN failed_logins + 1 >= $2 THEN 0 ELSE failed_logins + 1 END,
		        locked_until    = CASE WHEN failed_logins + 1 >= $2 THEN now() + $3::interval ELSE locked_until END
		WHERE   id              = $1`,
		s.ID,
		MaxFailedLogins,
		StaffLockout.String(),
	)
	return err
}

// CreateStaffSession stores the hash of a new session token.
func CreateStaffSession(ctx context.Context, db db.DBTX, staffID uuid.UUID, tokenHash []byte, expiresAt time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO staff_sessions (token_hash, staff_id, expires_at)
		VALUES      ($1, $2, $3)`,
		tokenHash,
		staffID,
		expiresAt,
	)
	return err
}

// GetStaffBySession loads the active staff member a live session belongs to, or pgx.ErrNoRows.
func GetStaffBySession(ctx context.Context, db db.DBTX, tokenHash []byte) (Staff, error) {
	var s Staff
	err := db.QueryRow(ctx, `
		SELECT      s.id, s.name, s.username, s.role, s.is_active, s.created_at
		FROM        staff_sessions ss
		INNER JOIN  staff s
		    ON      s.id            = ss.staff_id
		WHERE       ss.token_hash   = $1
		    AND     ss.expires_at   > now()
		    AND     s.is_active`,
		tokenHash,
	).Scan(&s.ID, &s.Name, &s.Username, &s.Role, &s.IsActive, &s.CreatedAt)
	return s, err
}

// DeleteStaffSession ends one session.
func DeleteStaffSession(ctx context.Context, db db.DBTX, tokenHash []byte) error {
	_, err := db.Exec(ctx, "DELETE FROM staff_sessions WHERE token_hash = $1", tokenHash)
	return err
}

// IsNotFound reports whether err means no row matched.
func IsNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

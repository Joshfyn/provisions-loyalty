package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"
)

// CreateOwnerSession stores a session by its token hash, until it expires.
func CreateOwnerSession(ctx context.Context, db db.DBTX, tokenHash []byte, expiresAt time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO owner_sessions (token_hash, expires_at)
		VALUES      ($1, $2)`,
		tokenHash,
		expiresAt,
	)
	return err
}

// OwnerSessionValid reports whether a session exists and has not expired.
func OwnerSessionValid(ctx context.Context, db db.DBTX, tokenHash []byte) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT      EXISTS (
		                SELECT  1
		                FROM    owner_sessions
		                WHERE   token_hash  = $1
		                    AND expires_at  > now()
		            )`,
		tokenHash,
	).Scan(&ok)
	return ok, err
}

// DeleteOwnerSession ends a session, and clears any that have expired.
func DeleteOwnerSession(ctx context.Context, db db.DBTX, tokenHash []byte) error {
	_, err := db.Exec(ctx, `
		DELETE FROM owner_sessions
		WHERE       token_hash  = $1
		    OR      expires_at  < now()`,
		tokenHash,
	)
	return err
}

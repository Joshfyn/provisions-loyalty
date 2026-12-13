package model

import (
	"context"
	"errors"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// ErrInsufficientPoints is returned when a change would take a balance below zero.
var ErrInsufficientPoints = errors.New("not enough points")

// ErrIdempotencyConflict is returned when a key was already used for a different change.
var ErrIdempotencyConflict = errors.New("idempotency key was already used for a different change")

// PointsEntry is one row of the loyalty ledger.
type PointsEntry struct {
	ID             uuid.UUID  `json:"id"`
	IdempotencyKey *uuid.UUID `json:"idempotency_key,omitempty"`
	CustomerID     uuid.UUID  `json:"-"`
	DeviceID       *uuid.UUID `json:"-"`
	PointsDelta    int64      `json:"points_delta"`
	Reason         string     `json:"reason"`
	Note           *string    `json:"note"`
	CreatedAt      time.Time  `json:"created_at"`
}

// SavePointsChange adds a redemption or adjustment row with the balance checked under a customer lock.
// It returns the balance after the change and whether the row is new; a repeated key returns the first row.
func (pe *PointsEntry) SavePointsChange(ctx context.Context, db db.DBTX) (int64, bool, error) {
	// serialise changes for one customer
	var locked uuid.UUID
	if err := db.QueryRow(ctx, "SELECT id FROM customers WHERE id = $1 FOR UPDATE", pe.CustomerID).Scan(&locked); err != nil {
		return 0, false, err
	}

	var existing PointsEntry
	err := existing.scan(db.QueryRow(ctx, `
		SELECT      `+pointsColumns+`
		FROM        loyalty_ledger
		WHERE       idempotency_key = $1`,
		pe.IdempotencyKey,
	))
	if err == nil {
		if existing.CustomerID != pe.CustomerID || existing.PointsDelta != pe.PointsDelta || existing.Reason != pe.Reason {
			return 0, false, ErrIdempotencyConflict
		}
		*pe = existing
		balance, err := PointsBalance(ctx, db, pe.CustomerID)
		return balance, false, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}

	balance, err := PointsBalance(ctx, db, pe.CustomerID)
	if err != nil {
		return 0, false, err
	}
	if balance+pe.PointsDelta < 0 {
		return balance, false, ErrInsufficientPoints
	}

	err = pe.scan(db.QueryRow(ctx, `
		INSERT INTO loyalty_ledger (customer_id, points_delta, reason, note, idempotency_key, device_id)
		VALUES      ($1, $2, $3, $4, $5, $6)
		RETURNING   `+pointsColumns,
		pe.CustomerID,
		pe.PointsDelta,
		pe.Reason,
		pe.Note,
		pe.IdempotencyKey,
		pe.DeviceID,
	))
	return balance + pe.PointsDelta, true, err
}

const pointsColumns = "id, idempotency_key, customer_id, device_id, points_delta, reason, note, created_at"

func (pe *PointsEntry) scan(row pgx.Row) error {
	return row.Scan(&pe.ID, &pe.IdempotencyKey, &pe.CustomerID, &pe.DeviceID, &pe.PointsDelta, &pe.Reason, &pe.Note, &pe.CreatedAt)
}

// PointsBalance sums a customer's ledger.
func PointsBalance(ctx context.Context, db db.DBTX, customerID uuid.UUID) (int64, error) {
	var balance int64
	err := db.QueryRow(ctx, `
		SELECT      COALESCE(SUM(points_delta), 0)
		FROM        loyalty_ledger
		WHERE       customer_id = $1`,
		customerID,
	).Scan(&balance)
	return balance, err
}

// GetRecentPoints lists a customer's latest ledger rows, newest first.
func GetRecentPoints(ctx context.Context, db db.DBTX, customerID uuid.UUID, limit int) ([]PointsEntry, error) {
	rows, err := db.Query(ctx, `
		SELECT      `+pointsColumns+`
		FROM        loyalty_ledger
		WHERE       customer_id = $1
		ORDER BY    created_at DESC, id
		LIMIT       $2`,
		customerID,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []PointsEntry{}
	for rows.Next() {
		var pe PointsEntry
		if err := pe.scan(rows); err != nil {
			return nil, err
		}
		pe.IdempotencyKey = nil
		entries = append(entries, pe)
	}
	return entries, rows.Err()
}

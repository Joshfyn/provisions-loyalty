package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"

	"github.com/gofrs/uuid"
)

type Device struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	IsActive   bool       `json:"is_active"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

func (d *Device) CreateDevice(ctx context.Context, db db.DBTX, keyHash string) error {
	return db.QueryRow(ctx, "INSERT INTO devices (name, key_hash) VALUES ($1, $2) RETURNING id, is_active, created_at", d.Name, keyHash).
		Scan(&d.ID, &d.IsActive, &d.CreatedAt)
}

func (d *Device) GetActiveDeviceByKeyHash(ctx context.Context, db db.DBTX, keyHash string) error {
	return db.QueryRow(ctx, "SELECT id, name, is_active, created_at, last_seen_at FROM devices WHERE key_hash = $1 AND is_active", keyHash).
		Scan(&d.ID, &d.Name, &d.IsActive, &d.CreatedAt, &d.LastSeenAt)
}

func (d *Device) TouchDevice(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, "UPDATE devices SET last_seen_at = now() WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at < now() - interval '1 minute')", d.ID)
	return err
}

func (d *Device) SetDeviceActive(ctx context.Context, db db.DBTX, active bool) (bool, error) {
	tag, err := db.Exec(ctx, "UPDATE devices SET is_active = $2 WHERE name = $1", d.Name, active)
	return tag.RowsAffected() == 1, err
}

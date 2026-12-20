package model

import (
	"context"
	"errors"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// Campaign is one message sent to a segment, with how many customers it reached and why others were left out.
type Campaign struct {
	ID               uuid.UUID `json:"id"`
	IdempotencyKey   uuid.UUID `json:"idempotency_key"`
	Segment          string    `json:"segment"`
	Template         string    `json:"template"`
	Queued           int       `json:"queued"`
	SkippedNoConsent int       `json:"skipped_no_consent"`
	SkippedToday     int       `json:"skipped_already_messaged_today"`
	CreatedAt        time.Time `json:"created_at"`
}

// CreateCampaign queues the message for every customer in the segment who agreed to messages and has had no
// marketing message today (Lagos time). It runs once per idempotency key; a repeat returns the first result.
func (cp *Campaign) CreateCampaign(ctx context.Context, db db.DBTX) error {
	err := db.QueryRow(ctx, `
		INSERT INTO campaigns (idempotency_key, segment, template)
		VALUES      ($1, $2, $3)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING   id, created_at`,
		cp.IdempotencyKey,
		cp.Segment,
		cp.Template,
	).Scan(&cp.ID, &cp.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return cp.getByKey(ctx, db)
	}
	if err != nil {
		return err
	}

	err = db.QueryRow(ctx, `
		WITH segment AS (
		    SELECT      c.id,
		                EXISTS (
		                    SELECT  1
		                    FROM    customer_consents cc
		                    WHERE   cc.customer_id  = c.id
		                        AND cc.granted
		                ) AS agreed
		    FROM        customers c
		    LEFT JOIN   customer_stats s
		        ON      s.customer_id = c.id
		    WHERE       CASE $2
		                    WHEN 'at_risk' THEN COALESCE(s.at_risk, false)
		                    WHEN 'all'     THEN true
		                    ELSE c.segment::text = $2
		                END
		), claimed AS (
		    INSERT INTO marketing_sends (customer_id, sent_on, campaign_id)
		    SELECT      id, (now() AT TIME ZONE 'Africa/Lagos')::date, $1
		    FROM        segment
		    WHERE       agreed
		    ON CONFLICT DO NOTHING
		    RETURNING   customer_id
		), queued AS (
		    INSERT INTO outbox_events (event_type, aggregate_id, payload)
		    SELECT      'campaign.message', gen_random_uuid(),
		                jsonb_build_object('customer_id', customer_id, 'campaign_id', $1::uuid, 'template', $3::text)
		    FROM        claimed
		    RETURNING   1
		)
		SELECT      (SELECT COUNT(*) FROM queued),
		            (SELECT COUNT(*) FROM segment WHERE NOT agreed),
		            (SELECT COUNT(*) FROM segment WHERE agreed) - (SELECT COUNT(*) FROM claimed)`,
		cp.ID,
		cp.Segment,
		cp.Template,
	).Scan(&cp.Queued, &cp.SkippedNoConsent, &cp.SkippedToday)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		UPDATE  campaigns
		SET     queued              = $2,
		        skipped_no_consent  = $3,
		        skipped_today       = $4
		WHERE   id                  = $1`,
		cp.ID,
		cp.Queued,
		cp.SkippedNoConsent,
		cp.SkippedToday,
	)
	return err
}

func (cp *Campaign) getByKey(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, `
		SELECT      id, segment, template, queued, skipped_no_consent, skipped_today, created_at
		FROM        campaigns
		WHERE       idempotency_key = $1`,
		cp.IdempotencyKey,
	).Scan(&cp.ID, &cp.Segment, &cp.Template, &cp.Queued, &cp.SkippedNoConsent, &cp.SkippedToday, &cp.CreatedAt)
}

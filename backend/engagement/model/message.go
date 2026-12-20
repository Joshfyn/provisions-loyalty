package model

import (
	"context"
	"errors"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// Message kinds.
const (
	KindReceipt     = "receipt"
	KindStockLow    = "stock_low"
	KindNameRequest = "name_request"
	KindReward      = "reward"
	KindTierReached = "tier_reached"
	KindCampaign    = "campaign"
)

// Channels.
const (
	ChannelWhatsApp = "whatsapp"
	ChannelSMS      = "sms"
)

// Delivery statuses reported by providers.
const (
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// Message is one message to a customer, or to the owner, made from an outbox event.
type Message struct {
	ID            uuid.UUID
	OutboxEventID uuid.UUID
	CustomerID    *uuid.UUID
	ToOwner       bool
	Kind          string
	// Body is the plain text, used for SMS and the console. WhatsApp sends the template.
	Body           string
	TemplateName   *string
	TemplateParams []string
	Attempts       int
}

// Recipient is where a message can go. The phone number is only used to send, never logged.
type Recipient struct {
	PhoneNumber string
	WhatsApp    bool
	SMS         bool
}

// CreateMessage queues the message. A second message for the same event is ignored.
func (m *Message) CreateMessage(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, `
		INSERT INTO messages (outbox_event_id, customer_id, to_owner, kind, body, template_name, template_params)
		VALUES      ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (outbox_event_id, kind) DO NOTHING`,
		m.OutboxEventID,
		m.CustomerID,
		m.ToOwner,
		m.Kind,
		m.Body,
		m.TemplateName,
		m.TemplateParams,
	)
	return err
}

// ClaimDueMessages leases due messages to this copy and counts the attempt. Copies never get the same message.
func ClaimDueMessages(ctx context.Context, db db.DBTX, limit int, lease time.Duration) ([]Message, error) {
	rows, err := db.Query(ctx, `
		UPDATE      messages m
		SET         status      = 'sending',
		            attempts    = m.attempts + 1,
		            lease_until = now() + make_interval(secs => $2)
		FROM        (
		                SELECT      id
		                FROM        messages
		                WHERE       status          = 'pending'
		                    AND     next_attempt_at <= now()
		                ORDER BY    next_attempt_at
		                LIMIT       $1
		                FOR UPDATE SKIP LOCKED
		            ) due
		WHERE       m.id = due.id
		RETURNING   m.id, m.outbox_event_id, m.customer_id, m.to_owner, m.kind, m.body,
		            m.template_name, m.template_params, m.attempts`,
		limit,
		lease.Seconds(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []Message{}
	for rows.Next() {
		var m Message
		err := rows.Scan(&m.ID, &m.OutboxEventID, &m.CustomerID, &m.ToOwner, &m.Kind, &m.Body,
			&m.TemplateName, &m.TemplateParams, &m.Attempts)
		if err != nil {
			return nil, err
		}
		messages = append(messages, m)
	}
	return messages, rows.Err()
}

// ReleaseStaleLeases puts back messages whose copy stopped before finishing them.
func ReleaseStaleLeases(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, `
		UPDATE  messages
		SET     status      = 'pending',
		        lease_until = NULL
		WHERE   status      = 'sending'
		    AND lease_until < now()`)
	return err
}

// GetRecipient loads the phone number and the channels the customer agreed to, at send time.
func (m *Message) GetRecipient(ctx context.Context, db db.DBTX) (Recipient, error) {
	var r Recipient
	err := db.QueryRow(ctx, `
		SELECT      c.phone_number,
		            COALESCE(bool_or(cc.granted) FILTER (WHERE cc.channel = 'whatsapp'), false),
		            COALESCE(bool_or(cc.granted) FILTER (WHERE cc.channel = 'sms'), false)
		FROM        customers c
		LEFT JOIN   customer_consents cc
		    ON      cc.customer_id = c.id
		WHERE       c.id = $1
		GROUP BY    c.phone_number`,
		m.CustomerID,
	).Scan(&r.PhoneNumber, &r.WhatsApp, &r.SMS)
	return r, err
}

// RecordAttempt adds one send attempt to the attempt log.
func (m *Message) RecordAttempt(ctx context.Context, db db.DBTX, channel, provider, providerMessageID string, sendErr error) error {
	var errText, providerID *string
	if sendErr != nil {
		text := sendErr.Error()
		errText = &text
	} else {
		providerID = &providerMessageID
	}
	_, err := db.Exec(ctx, `
		INSERT INTO message_attempts (message_id, channel, provider, succeeded, provider_message_id, error)
		VALUES      ($1, $2, $3, $4, $5, $6)`,
		m.ID,
		channel,
		provider,
		sendErr == nil,
		providerID,
		errText,
	)
	return err
}

// MarkSent records which channel and provider took the message.
func (m *Message) MarkSent(ctx context.Context, db db.DBTX, channel, provider, providerMessageID string) error {
	_, err := db.Exec(ctx, `
		UPDATE  messages
		SET     status              = 'sent',
		        channel             = $2,
		        provider            = $3,
		        provider_message_id = $4,
		        sent_at             = now(),
		        lease_until         = NULL,
		        last_error          = NULL
		WHERE   id                  = $1`,
		m.ID,
		channel,
		provider,
		providerMessageID,
	)
	return err
}

// ScheduleRetry puts the message back to be tried again at the given time.
func (m *Message) ScheduleRetry(ctx context.Context, db db.DBTX, at time.Time, lastError string) error {
	_, err := db.Exec(ctx, `
		UPDATE  messages
		SET     status          = 'pending',
		        next_attempt_at = $2,
		        lease_until     = NULL,
		        last_error      = $3
		WHERE   id              = $1`,
		m.ID,
		at,
		lastError,
	)
	return err
}

// Defer puts the message back without counting the attempt, for when a provider cap is reached.
func (m *Message) Defer(ctx context.Context, db db.DBTX, at time.Time) error {
	_, err := db.Exec(ctx, `
		UPDATE  messages
		SET     status          = 'pending',
		        attempts        = attempts - 1,
		        next_attempt_at = $2,
		        lease_until     = NULL
		WHERE   id              = $1`,
		m.ID,
		at,
	)
	return err
}

// Finish ends the message as failed or skipped with the reason.
func (m *Message) Finish(ctx context.Context, db db.DBTX, status, reason string) error {
	_, err := db.Exec(ctx, `
		UPDATE  messages
		SET     status      = $2,
		        lease_until = NULL,
		        last_error  = $3
		WHERE   id          = $1`,
		m.ID,
		status,
		reason,
	)
	return err
}

// ApplyDeliveryStatus moves a sent message to delivered or failed from a provider report.
// It reports false when no sent message matches, such as a repeat report.
func ApplyDeliveryStatus(ctx context.Context, db db.DBTX, provider, providerMessageID, status string) (bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		UPDATE      messages
		SET         status          = $3::message_status,
		            delivered_at    = CASE WHEN $3 = 'delivered' THEN now() END,
		            last_error      = CASE WHEN $3 = 'failed' THEN 'provider reported failed' END
		WHERE       provider            = $1
		    AND     provider_message_id = $2
		    AND     status              = 'sent'
		RETURNING   id`,
		provider,
		providerMessageID,
		status,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

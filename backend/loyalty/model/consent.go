package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// Channels customers can agree to messages on.
var Channels = []string{"whatsapp", "sms"}

// Consent sources.
const (
	ConsentFromTill    = "till"
	ConsentFromOwner   = "owner"
	ConsentFromInbound = "inbound_message"
)

// Inbound reply actions.
const (
	InboundOptedOut = "opted_out"
	InboundOptedIn  = "opted_in"
	InboundIgnored  = "ignored"
)

// stopWords and startWords are replies that turn consent off or on.
var (
	stopWords  = map[string]bool{"STOP": true, "UNSUBSCRIBE": true, "END": true, "QUIT": true, "CANCEL": true, "STOPALL": true}
	startWords = map[string]bool{"START": true, "SUBSCRIBE": true, "UNSTOP": true}
)

// Consent is a customer's current choice for one channel.
type Consent struct {
	Granted   bool      `json:"granted"`
	Source    string    `json:"source"`
	ChangedAt time.Time `json:"changed_at"`
}

// ConsentChange is a request to set consent on one channel.
type ConsentChange struct {
	CustomerID uuid.UUID
	Channel    string
	Granted    bool
	Source     string
	Note       *string
}

// SetConsent saves the choice and adds a history row when it changes. It reports whether it changed.
func (cc *ConsentChange) SetConsent(ctx context.Context, db db.DBTX) (bool, error) {
	var current bool
	err := db.QueryRow(ctx, `
		SELECT      granted
		FROM        customer_consents
		WHERE       customer_id = $1
		    AND     channel     = $2
		FOR UPDATE`,
		cc.CustomerID,
		cc.Channel,
	).Scan(&current)
	switch {
	case err == nil && current == cc.Granted:
		return false, nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return false, err
	}

	_, err = db.Exec(ctx, `
		INSERT INTO customer_consents (customer_id, channel, granted, source)
		VALUES      ($1, $2, $3, $4)
		ON CONFLICT (customer_id, channel) DO UPDATE
		SET         granted     = EXCLUDED.granted,
		            source      = EXCLUDED.source,
		            changed_at  = now()`,
		cc.CustomerID,
		cc.Channel,
		cc.Granted,
		cc.Source,
	)
	if err != nil {
		return false, err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO consent_history (customer_id, channel, granted, source, note)
		VALUES      ($1, $2, $3, $4, $5)`,
		cc.CustomerID,
		cc.Channel,
		cc.Granted,
		cc.Source,
		cc.Note,
	)
	return err == nil, err
}

// GetConsents returns the customer's choice per channel. Channels never answered are left out, which means no.
func GetConsents(ctx context.Context, db db.DBTX, customerID uuid.UUID) (map[string]Consent, error) {
	rows, err := db.Query(ctx, `
		SELECT      channel, granted, source, changed_at
		FROM        customer_consents
		WHERE       customer_id = $1`,
		customerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	consents := map[string]Consent{}
	for rows.Next() {
		var channel string
		var c Consent
		if err := rows.Scan(&channel, &c.Granted, &c.Source, &c.ChangedAt); err != nil {
			return nil, err
		}
		consents[channel] = c
	}
	return consents, rows.Err()
}

// InboundMessage is a customer's reply from a messaging provider.
type InboundMessage struct {
	ProviderMessageID string
	Channel           string
	CustomerID        *uuid.UUID
	Text              string
}

// ReplyKeyword returns STOP or START style keyword in the reply, or "" for anything else.
func ReplyKeyword(text string) string {
	word := strings.ToUpper(strings.Trim(strings.TrimSpace(text), ".!"))
	if stopWords[word] || startWords[word] {
		return word
	}
	return ""
}

// ProcessInboundMessage records a reply once and applies STOP or START to that channel.
// It returns the action, and the first action for a message seen before.
func (im *InboundMessage) ProcessInboundMessage(ctx context.Context, db db.DBTX) (string, error) {
	keyword := ReplyKeyword(im.Text)
	action := InboundIgnored
	if im.CustomerID != nil && stopWords[keyword] {
		action = InboundOptedOut
	}
	if im.CustomerID != nil && startWords[keyword] {
		action = InboundOptedIn
	}

	var storedKeyword *string
	if keyword != "" {
		storedKeyword = &keyword
	}
	var id int64
	err := db.QueryRow(ctx, `
		INSERT INTO inbound_messages (provider_message_id, channel, customer_id, keyword, action)
		VALUES      ($1, $2, $3, $4, $5)
		ON CONFLICT (provider_message_id) DO NOTHING
		RETURNING   id`,
		im.ProviderMessageID,
		im.Channel,
		im.CustomerID,
		storedKeyword,
		action,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		var first string
		err := db.QueryRow(ctx, "SELECT action FROM inbound_messages WHERE provider_message_id = $1", im.ProviderMessageID).Scan(&first)
		return first, err
	}
	if err != nil || action == InboundIgnored {
		return action, err
	}

	note := "reply " + keyword
	change := ConsentChange{
		CustomerID: *im.CustomerID,
		Channel:    im.Channel,
		Granted:    action == InboundOptedIn,
		Source:     ConsentFromInbound,
		Note:       &note,
	}
	_, err = change.SetConsent(ctx, db)
	return action, err
}

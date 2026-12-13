package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"

	"github.com/gofrs/uuid"
)

type PaymentMethod string

const (
	PaymentPOSCard      PaymentMethod = "pos_card"
	PaymentBankTransfer PaymentMethod = "bank_transfer"
	PaymentCash         PaymentMethod = "cash"
)

type LoyaltyReason string

const (
	ReasonPurchase       LoyaltyReason = "purchase"
	ReasonRedemption     LoyaltyReason = "redemption"
	ReasonAdjustment     LoyaltyReason = "adjustment"
	ReasonMilestoneBonus LoyaltyReason = "milestone_bonus"
)

type Transaction struct {
	ID              uuid.UUID     `json:"id"`
	IdempotencyKey  uuid.UUID     `json:"idempotency_key"`
	CustomerID      *uuid.UUID    `json:"customer_id"`
	TotalAmountKobo int64         `json:"total_amount_kobo"`
	PaymentMethod   PaymentMethod `json:"payment_method"`
	DeviceID        *string       `json:"device_id"`
	OccurredAt      time.Time     `json:"occurred_at"`
	SyncedAt        time.Time     `json:"synced_at"`
}

type TransactionItem struct {
	ProductID          int64
	QuantityOrGrams    int64
	UnitPriceKobo      int64
	LineTotalKobo      int64
	CataloguePriceKobo *int64
	PriceMismatch      bool
}

type LoyaltyEntry struct {
	CustomerID    uuid.UUID
	TransactionID uuid.UUID
	PointsDelta   int64
	Reason        LoyaltyReason
}

const transactionColumns = "id, idempotency_key, customer_id, total_amount_kobo, payment_method, device_id, occurred_at, synced_at"

func (t *Transaction) GetTransactionByIdempotencyKey(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, "SELECT "+transactionColumns+" FROM transactions WHERE idempotency_key = $1", t.IdempotencyKey).Scan(
		&t.ID, &t.IdempotencyKey, &t.CustomerID, &t.TotalAmountKobo, &t.PaymentMethod, &t.DeviceID, &t.OccurredAt, &t.SyncedAt,
	)
}

func (t *Transaction) CreateTransaction(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, `
		INSERT INTO transactions (idempotency_key, customer_id, total_amount_kobo, payment_method, device_id, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id, synced_at`,
		t.IdempotencyKey, t.CustomerID, t.TotalAmountKobo, t.PaymentMethod, t.DeviceID, t.OccurredAt,
	).Scan(&t.ID, &t.SyncedAt)
}

func (t *Transaction) CreateTransactionItems(ctx context.Context, db db.DBTX, items []TransactionItem) error {
	productIDs := make([]int64, len(items))
	quantities := make([]int64, len(items))
	unitPrices := make([]int64, len(items))
	lineTotals := make([]int64, len(items))
	cataloguePrices := make([]*int64, len(items))
	mismatches := make([]bool, len(items))
	for i, item := range items {
		productIDs[i] = item.ProductID
		quantities[i] = item.QuantityOrGrams
		unitPrices[i] = item.UnitPriceKobo
		lineTotals[i] = item.LineTotalKobo
		cataloguePrices[i] = item.CataloguePriceKobo
		mismatches[i] = item.PriceMismatch
	}

	_, err := db.Exec(ctx, `
		INSERT INTO transaction_items
			(transaction_id, product_id, quantity_or_grams, unit_price_kobo, line_total_kobo, catalogue_price_kobo, price_mismatch)
		SELECT $1, * FROM UNNEST($2::bigint[], $3::int[], $4::bigint[], $5::bigint[], $6::bigint[], $7::bool[])`,
		t.ID, productIDs, quantities, unitPrices, lineTotals, cataloguePrices, mismatches,
	)
	return err
}

func (t *Transaction) GetPurchasePoints(ctx context.Context, db db.DBTX) (int64, error) {
	var points int64
	err := db.QueryRow(ctx, `
		SELECT COALESCE(SUM(points_delta), 0)::bigint
		FROM loyalty_ledger
		WHERE transaction_id = $1 AND reason = 'purchase'`, t.ID).Scan(&points)
	return points, err
}

func (l *LoyaltyEntry) CreateLoyaltyEntry(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, `
		INSERT INTO loyalty_ledger (customer_id, transaction_id, points_delta, reason)
		VALUES ($1, $2, $3, $4)`,
		l.CustomerID, l.TransactionID, l.PointsDelta, l.Reason,
	)
	return err
}

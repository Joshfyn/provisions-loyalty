package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"
)

// CustomerExportRow is one customer in the export, for the owner's own records.
type CustomerExportRow struct {
	ID            string
	PhoneNumber   string
	Name          *string
	Segment       string
	BulkTier      *string
	Visits90d     int64
	Spend90dKobo  int64
	LastVisitAt   *time.Time
	PointsBalance int64
	WhatsApp      bool
	SMS           bool
}

// SaleExportRow is one sale in the export.
type SaleExportRow struct {
	ID            string
	OccurredAt    time.Time
	TotalKobo     int64
	PaymentMethod string
	PhoneNumber   *string
	Till          *string
	PointsAwarded int64
}

// GetCustomerExport lists every customer with their stats and consent, oldest first.
func GetCustomerExport(ctx context.Context, db db.DBTX) ([]CustomerExportRow, error) {
	rows, err := db.Query(ctx, `
		SELECT      c.id::text, c.phone_number, c.full_name, c.segment::text, s.bulk_tier,
		            COALESCE(s.visits_90d, 0), COALESCE(s.spend_90d_kobo, 0), s.last_visit_at,
		            COALESCE((SELECT SUM(l.points_delta) FROM loyalty_ledger l WHERE l.customer_id = c.id), 0),
		            COALESCE(bool_or(cc.granted) FILTER (WHERE cc.channel = 'whatsapp'), false),
		            COALESCE(bool_or(cc.granted) FILTER (WHERE cc.channel = 'sms'), false)
		FROM        customers c
		LEFT JOIN   customer_stats s
		    ON      s.customer_id = c.id
		LEFT JOIN   customer_consents cc
		    ON      cc.customer_id = c.id
		GROUP BY    c.id, s.customer_id
		ORDER BY    c.created_at, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []CustomerExportRow{}
	for rows.Next() {
		var r CustomerExportRow
		err := rows.Scan(&r.ID, &r.PhoneNumber, &r.Name, &r.Segment, &r.BulkTier, &r.Visits90d, &r.Spend90dKobo,
			&r.LastVisitAt, &r.PointsBalance, &r.WhatsApp, &r.SMS)
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetSalesExport lists sales in [from, to), oldest first.
func GetSalesExport(ctx context.Context, db db.DBTX, from, to time.Time) ([]SaleExportRow, error) {
	rows, err := db.Query(ctx, `
		SELECT      t.id::text, t.occurred_at, t.total_amount_kobo, t.payment_method::text, c.phone_number, d.name,
		            COALESCE((SELECT SUM(l.points_delta) FROM loyalty_ledger l WHERE l.transaction_id = t.id), 0)
		FROM        transactions t
		LEFT JOIN   customers c
		    ON      c.id = t.customer_id
		LEFT JOIN   devices d
		    ON      d.id::text = t.device_id::text
		WHERE       t.occurred_at >= $1
		    AND     t.occurred_at <  $2
		ORDER BY    t.occurred_at, t.id`,
		from,
		to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []SaleExportRow{}
	for rows.Next() {
		var r SaleExportRow
		if err := rows.Scan(&r.ID, &r.OccurredAt, &r.TotalKobo, &r.PaymentMethod, &r.PhoneNumber, &r.Till, &r.PointsAwarded); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

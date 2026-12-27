package model

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// ErrNoVendor is returned when feedback is given for an inbound with no supplier.
var ErrNoVendor = errors.New("this inbound has no vendor to rate")

// ErrFeedbackTooEarly is returned when feedback is given for an inbound that is still a draft.
var ErrFeedbackTooEarly = errors.New("send the inbound to the vendor before rating them")

// ErrNoContact is returned when a supplier would have no phone number and no email.
var ErrNoContact = errors.New("give a phone number or an email to reach the vendor")

// Vendor is how to reach an inbound's supplier and how they have done before.
type Vendor struct {
	PhoneNumber    *string    `json:"phone_number"`
	Email          *string    `json:"email"`
	AverageRating  *float64   `json:"average_rating"`
	RatingCount    int        `json:"rating_count"`
	RecentFeedback []Feedback `json:"recent_feedback"`
}

// Feedback is the owner's rating of a vendor for one inbound, 1 to 5, with an optional comment.
type Feedback struct {
	PurchaseOrderID string    `json:"purchase_order_id"`
	Rating          int       `json:"rating"`
	Comment         *string   `json:"comment"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// loadVendor loads the supplier's contact, rating and last five comments from other inbounds, and this inbound's feedback.
func (po *PurchaseOrder) loadVendor(ctx context.Context, db db.DBTX) error {
	if po.SupplierID == nil {
		return nil
	}
	v := Vendor{RecentFeedback: []Feedback{}}
	err := db.QueryRow(ctx, `
		SELECT      s.phone_number, s.email,
		            (SELECT ROUND(AVG(rating), 1)::float8 FROM supplier_feedback WHERE supplier_id = s.id),
		            (SELECT COUNT(*) FROM supplier_feedback WHERE supplier_id = s.id)
		FROM        suppliers s
		WHERE       s.id    = $1`,
		*po.SupplierID,
	).Scan(&v.PhoneNumber, &v.Email, &v.AverageRating, &v.RatingCount)
	if err != nil {
		return err
	}

	rows, err := db.Query(ctx, `
		SELECT      purchase_order_id::text, rating, comment, updated_at
		FROM        supplier_feedback
		WHERE       supplier_id     = $1
		ORDER BY    updated_at DESC
		LIMIT       6`,
		*po.SupplierID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var f Feedback
		if err := rows.Scan(&f.PurchaseOrderID, &f.Rating, &f.Comment, &f.UpdatedAt); err != nil {
			return err
		}
		if f.PurchaseOrderID == po.ID.String() {
			po.Feedback = &f
		} else if len(v.RecentFeedback) < 5 {
			v.RecentFeedback = append(v.RecentFeedback, f)
		}
	}
	po.Vendor = &v
	return rows.Err()
}

// SetNotes saves the inbound's notes; an empty note clears them.
func (po *PurchaseOrder) SetNotes(ctx context.Context, db db.DBTX, notes *string) error {
	tag, err := db.Exec(ctx, "UPDATE purchase_orders SET notes = $2 WHERE id = $1", po.ID, notes)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// SetFeedback saves the owner's rating of the vendor for this inbound, replacing an earlier one.
func (po *PurchaseOrder) SetFeedback(ctx context.Context, db db.DBTX, rating int, comment *string) error {
	var supplierID *int64
	var status string
	err := db.QueryRow(ctx, "SELECT supplier_id, status FROM purchase_orders WHERE id = $1", po.ID).Scan(&supplierID, &status)
	if err != nil {
		return err
	}
	if supplierID == nil {
		return ErrNoVendor
	}
	if status == "draft" {
		return ErrFeedbackTooEarly
	}

	_, err = db.Exec(ctx, `
		INSERT INTO supplier_feedback (purchase_order_id, supplier_id, rating, comment)
		VALUES      ($1, $2, $3, $4)
		ON CONFLICT (purchase_order_id) DO UPDATE
		SET         rating      = EXCLUDED.rating,
		            comment     = EXCLUDED.comment,
		            updated_at  = now()`,
		po.ID,
		*supplierID,
		rating,
		comment,
	)
	return err
}

// UpdateSupplier changes a supplier's name and contact. A nil field stays as it is; an empty string clears it.
// A supplier must keep a phone number or an email.
func (s *Supplier) UpdateSupplier(ctx context.Context, db db.DBTX, name, phoneNumber, email *string) error {
	err := db.QueryRow(ctx, `
		UPDATE      suppliers
		SET         name            = COALESCE($2, name),
		            phone_number    = CASE WHEN $3::text IS NULL THEN phone_number ELSE NULLIF($3, '') END,
		            email           = CASE WHEN $4::text IS NULL THEN email ELSE NULLIF($4, '') END
		WHERE       id              = $1
		RETURNING   name, phone_number, email, lead_time_days, is_active, created_at`,
		s.ID,
		name,
		phoneNumber,
		email,
	).Scan(&s.Name, &s.PhoneNumber, &s.Email, &s.LeadTimeDays, &s.IsActive, &s.CreatedAt)
	if err != nil {
		return err
	}
	if s.PhoneNumber == nil && s.Email == nil {
		return ErrNoContact
	}
	return nil
}

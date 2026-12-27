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

// ErrNotSeller is returned when a trip's feedback names a vendor that sold nothing on the trip.
var ErrNotSeller = errors.New("pick a seller from this shopping trip")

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
	SupplierID      int64     `json:"supplier_id"`
	Rating          int       `json:"rating"`
	Comment         *string   `json:"comment"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// TripSeller is a vendor who sold items on a shopping trip, how to reach them, and the trip's rating of them.
type TripSeller struct {
	SupplierID  int64     `json:"supplier_id"`
	Name        string    `json:"name"`
	PhoneNumber *string   `json:"phone_number"`
	Email       *string   `json:"email"`
	Feedback    *Feedback `json:"feedback"`
}

// loadSellers loads the vendors named on a trip's lines, with this trip's feedback for each.
func (po *PurchaseOrder) loadSellers(ctx context.Context, db db.DBTX) error {
	rows, err := db.Query(ctx, `
		SELECT      s.id, s.name, s.phone_number, s.email, f.rating, f.comment, f.updated_at
		FROM        suppliers s
		LEFT JOIN   supplier_feedback f
		    ON      f.supplier_id       = s.id
		    AND     f.purchase_order_id = $1
		WHERE       s.id IN (SELECT supplier_id FROM purchase_order_lines WHERE purchase_order_id = $1)
		ORDER BY    s.name`,
		po.ID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	po.Sellers = []TripSeller{}
	for rows.Next() {
		var s TripSeller
		var rating *int
		var comment *string
		var updated *time.Time
		if err := rows.Scan(&s.SupplierID, &s.Name, &s.PhoneNumber, &s.Email, &rating, &comment, &updated); err != nil {
			return err
		}
		if rating != nil {
			s.Feedback = &Feedback{PurchaseOrderID: po.ID.String(), SupplierID: s.SupplierID, Rating: *rating, Comment: comment, UpdatedAt: *updated}
		}
		po.Sellers = append(po.Sellers, s)
	}
	return rows.Err()
}

// loadVendor loads the supplier's contact, rating and last five comments from other inbounds, and this inbound's
// feedback. A trip loads its sellers instead.
func (po *PurchaseOrder) loadVendor(ctx context.Context, db db.DBTX) error {
	if po.IsTrip {
		return po.loadSellers(ctx, db)
	}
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
		SELECT      purchase_order_id::text, supplier_id, rating, comment, updated_at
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
		if err := rows.Scan(&f.PurchaseOrderID, &f.SupplierID, &f.Rating, &f.Comment, &f.UpdatedAt); err != nil {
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

// SetFeedback saves the owner's rating of the vendor for this inbound, replacing an earlier one. A trip rates
// one of its sellers, named by sellerID.
func (po *PurchaseOrder) SetFeedback(ctx context.Context, db db.DBTX, rating int, comment *string, sellerID *int64) error {
	var supplierID *int64
	var status string
	var isTrip bool
	err := db.QueryRow(ctx, "SELECT supplier_id, status, is_trip FROM purchase_orders WHERE id = $1", po.ID).Scan(&supplierID, &status, &isTrip)
	if err != nil {
		return err
	}
	if isTrip {
		var sold bool
		if sellerID != nil {
			err = db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM purchase_order_lines WHERE purchase_order_id = $1 AND supplier_id = $2)", po.ID, *sellerID).Scan(&sold)
			if err != nil {
				return err
			}
		}
		if !sold {
			return ErrNotSeller
		}
		supplierID = sellerID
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
		ON CONFLICT (purchase_order_id, supplier_id) DO UPDATE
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

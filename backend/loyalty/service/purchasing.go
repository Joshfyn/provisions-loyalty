package service

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// respondWithError sends a dto.ErrorResponse.
func respondWithError(c *gin.Context, status int, code, message string) {
	c.JSON(status, dto.ErrorResponse{Error: code, Message: message})
}

func toOrderLines(reqs []dto.OrderLineRequest) []model.NewOrderLine {
	lines := make([]model.NewOrderLine, len(reqs))
	for i, r := range reqs {
		lines[i] = model.NewOrderLine{
			SKU:             r.SKU,
			PackName:        r.PackName,
			QuantityOrdered: r.QuantityOrdered,
			UnitCostKobo:    &r.UnitCostKobo,
		}
	}
	return lines
}

func toLineQuantities(reqs []dto.LineQuantityRequest) []model.LineQuantity {
	quantities := make([]model.LineQuantity, len(reqs))
	for i, r := range reqs {
		quantities[i] = model.LineQuantity{
			LineID:      r.LineID,
			Quantity:    r.Quantity,
			Reason:      r.Reason,
			BatchNumber: r.BatchNumber,
		}
		// format already checked by the binding tag
		if r.ExpiryDate != nil {
			if d, err := time.Parse(time.DateOnly, *r.ExpiryDate); err == nil {
				quantities[i].ExpiryDate = &d
			}
		}
	}
	return quantities
}

// respondPurchaseError maps a purchasing error to its response, and reports whether it did.
func respondPurchaseError(c *gin.Context, err error) bool {
	var unknown *model.UnknownProductError
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "purchase order or item not found")
	case errors.As(err, &unknown):
		respondWithError(c, http.StatusBadRequest, dto.CodeUnknownProduct, unknown.Error())
	case errors.Is(err, model.ErrUnknownLine):
		respondWithError(c, http.StatusBadRequest, dto.CodeUnknownLine, err.Error())
	case errors.Is(err, model.ErrOrderNotEditable):
		respondWithError(c, http.StatusConflict, dto.CodeOrderNotEditable, err.Error())
	case errors.Is(err, model.ErrOrderNotReceivable):
		respondWithError(c, http.StatusConflict, dto.CodeOrderNotReceivable, err.Error())
	case errors.Is(err, model.ErrOverReceipt):
		respondWithError(c, http.StatusConflict, dto.CodeOverReceipt, err.Error())
	case errors.Is(err, model.ErrOrderNotCancellable):
		respondWithError(c, http.StatusConflict, dto.CodeOrderNotCancellable, err.Error())
	case errors.Is(err, model.ErrOverReturn):
		respondWithError(c, http.StatusConflict, dto.CodeOverReturn, err.Error())
	case errors.Is(err, model.ErrCostAlreadySet):
		respondWithError(c, http.StatusConflict, dto.CodeCostAlreadySet, err.Error())
	case errors.Is(err, model.ErrItemResolved):
		respondWithError(c, http.StatusConflict, dto.CodeItemResolved, err.Error())
	case errors.Is(err, model.ErrUnitMismatch):
		respondWithError(c, http.StatusConflict, dto.CodeUnitMismatch, err.Error())
	case errors.Is(err, model.ErrTripLines):
		respondWithError(c, http.StatusConflict, dto.CodeTripLines, err.Error())
	case errors.Is(err, model.ErrEmptyTrip):
		respondWithError(c, http.StatusConflict, dto.CodeEmptyTrip, err.Error())
	case errors.Is(err, model.ErrNotTrip):
		respondWithError(c, http.StatusConflict, dto.CodeNotTrip, err.Error())
	case errors.Is(err, model.ErrNotSeller):
		respondWithError(c, http.StatusBadRequest, dto.CodeNotSeller, err.Error())
	case errors.Is(err, model.ErrNoVendor):
		respondWithError(c, http.StatusConflict, dto.CodeNoVendor, err.Error())
	case errors.Is(err, model.ErrFeedbackTooEarly):
		respondWithError(c, http.StatusConflict, dto.CodeFeedbackTooEarly, err.Error())
	case errors.Is(err, model.ErrReviewIncomplete):
		respondWithError(c, http.StatusConflict, dto.CodeReviewIncomplete, err.Error())
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		respondWithError(c, http.StatusBadRequest, dto.CodeValidation, "supplier does not exist")
	default:
		return false
	}
	return true
}

func (svc *LoyaltyService) respondPurchaseOrder(c *gin.Context, status int, id uuid.UUID) {
	po := model.PurchaseOrder{ID: id}
	if err := po.GetPurchaseOrder(c.Request.Context(), svc.DB); err != nil {
		if respondPurchaseError(c, err) {
			return
		}
		svc.Logger.WithField("purchaseOrderID", id).Errorf(c.Request, "GetPurchaseOrder failed to load the order: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(status, po)
}

// CreateSupplier adds a supplier.
func (svc *LoyaltyService) CreateSupplier(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCreateSupplier).(dto.CreateSupplierRequest)

	supplier := model.Supplier{
		Name:         req.Name,
		PhoneNumber:  req.PhoneNumber,
		Email:        req.Email,
		LeadTimeDays: 2,
	}
	if req.LeadTimeDays != nil {
		supplier.LeadTimeDays = *req.LeadTimeDays
	}
	err := supplier.CreateSupplier(c.Request.Context(), svc.DB)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		respondWithError(c, http.StatusConflict, dto.CodeSupplierExists, "a supplier with this name already exists")
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "CreateSupplier failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusCreated, supplier)
}

// GetSuppliers lists suppliers.
func (svc *LoyaltyService) GetSuppliers(c *gin.Context) {
	var supplier model.Supplier
	suppliers, err := supplier.GetSuppliers(c.Request.Context(), svc.DB)
	if err != nil {
		svc.Logger.Errorf(c.Request, "GetSuppliers failed to list: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"suppliers": suppliers})
}

// CreatePurchaseOrder saves a draft order.
func (svc *LoyaltyService) CreatePurchaseOrder(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCreatePurchaseOrder).(dto.CreatePurchaseOrderRequest)

	po := model.PurchaseOrder{Reference: req.Reference, Notes: req.Notes, IsTrip: req.IsTrip}
	if !req.IsTrip {
		po.SupplierID = &req.SupplierID
	}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return po.CreatePurchaseOrder(c.Request.Context(), tx, toOrderLines(req.Lines))
	})
	if err != nil {
		if respondPurchaseError(c, err) {
			return
		}
		svc.Logger.Errorf(c.Request, "CreatePurchaseOrder failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	svc.respondPurchaseOrder(c, http.StatusCreated, po.ID)
}

// GetPurchaseOrder returns an order with its lines.
func (svc *LoyaltyService) GetPurchaseOrder(c *gin.Context) {
	id := uuid.FromStringOrNil(c.MustGet(middleware.ReqBodyOrderID).(string))
	svc.respondPurchaseOrder(c, http.StatusOK, id)
}

// ReplaceOrderLines swaps the lines of a draft order.
func (svc *LoyaltyService) ReplaceOrderLines(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyReplaceOrderLines).(dto.ReplaceOrderLinesRequest)

	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return po.ReplaceLines(c.Request.Context(), tx, toOrderLines(req.Lines))
	})
	svc.finishOrderChange(c, "ReplaceOrderLines", po.ID, err)
}

// MarkOrdered sends a draft order to the supplier.
func (svc *LoyaltyService) MarkOrdered(c *gin.Context) {
	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(c.MustGet(middleware.ReqBodyOrderID).(string))}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return po.MarkOrdered(c.Request.Context(), tx)
	})
	svc.finishOrderChange(c, "MarkOrdered", po.ID, err)
}

// UpdateSupplier changes a supplier's name or how to reach them.
func (svc *LoyaltyService) UpdateSupplier(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyUpdateSupplier).(dto.UpdateSupplierRequest)

	supplier := model.Supplier{ID: req.ID}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return supplier.UpdateSupplier(c.Request.Context(), tx, req.Name, req.PhoneNumber, req.Email)
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "supplier not found")
	case errors.Is(err, model.ErrNoContact):
		respondWithError(c, http.StatusBadRequest, dto.CodeValidation, err.Error())
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		respondWithError(c, http.StatusConflict, dto.CodeSupplierExists, "a supplier with this name already exists")
	case err != nil:
		svc.failInternal(c, "UpdateSupplier failed to commit", err)
	default:
		c.JSON(http.StatusOK, supplier)
	}
}

// SetOrderNotes saves an inbound's notes.
func (svc *LoyaltyService) SetOrderNotes(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyOrderNotes).(dto.OrderNotesRequest)

	var notes *string
	if req.Notes != "" {
		notes = &req.Notes
	}
	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	err := po.SetNotes(c.Request.Context(), svc.DB, notes)
	svc.finishOrderChange(c, "SetOrderNotes", po.ID, err)
}

// SetVendorFeedback saves the owner's rating of the vendor for one inbound.
func (svc *LoyaltyService) SetVendorFeedback(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyFeedback).(dto.FeedbackRequest)

	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	err := po.SetFeedback(c.Request.Context(), svc.DB, req.Rating, req.Comment, req.SupplierID)
	svc.finishOrderChange(c, "SetVendorFeedback", po.ID, err)
}

// CancelPurchaseOrder cancels a draft, or a sent order before anything has arrived.
func (svc *LoyaltyService) CancelPurchaseOrder(c *gin.Context) {
	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(c.MustGet(middleware.ReqBodyOrderID).(string))}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return po.CancelOrder(c.Request.Context(), tx)
	})
	svc.finishOrderChange(c, "CancelPurchaseOrder", po.ID, err)
}

// ReceivePurchaseOrder books a delivery into stock. A repeated idempotency key changes nothing.
func (svc *LoyaltyService) ReceivePurchaseOrder(c *gin.Context) {
	svc.stockEvent(c, "ReceivePurchaseOrder", "receipt", func(ctx context.Context, tx pgx.Tx, po *model.PurchaseOrder, quantities []model.LineQuantity) error {
		_, err := po.Receive(ctx, tx, quantities, false, nil)
		return err
	})
}

// ReturnToSupplier sends received stock back. A repeated idempotency key changes nothing.
func (svc *LoyaltyService) ReturnToSupplier(c *gin.Context) {
	svc.stockEvent(c, "ReturnToSupplier", "return", func(ctx context.Context, tx pgx.Tx, po *model.PurchaseOrder, quantities []model.LineQuantity) error {
		return po.ReturnToSupplier(ctx, tx, quantities)
	})
}

func (svc *LoyaltyService) stockEvent(c *gin.Context, name, kind string, apply func(context.Context, pgx.Tx, *model.PurchaseOrder, []model.LineQuantity) error) {
	req := c.MustGet(middleware.ReqBodyStockEvent).(dto.StockEventRequest)
	ctx := c.Request.Context()

	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	if err := po.GetPurchaseOrder(ctx, svc.DB); err != nil {
		svc.finishOrderChange(c, name, po.ID, err)
		return
	}
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		claimed, err := po.ClaimEvent(ctx, tx, uuid.FromStringOrNil(req.IdempotencyKey), kind, nil)
		if err != nil || !claimed {
			return err
		}
		return apply(ctx, tx, &po, toLineQuantities(req.Lines))
	})
	svc.finishOrderChange(c, name, po.ID, err)
}

func (svc *LoyaltyService) finishOrderChange(c *gin.Context, name string, id uuid.UUID, err error) {
	if err != nil {
		if respondPurchaseError(c, err) {
			return
		}
		svc.Logger.WithField("purchaseOrderID", id).Errorf(c.Request, "%s failed to commit: %v", name, err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	svc.respondPurchaseOrder(c, http.StatusOK, id)
}

// ListPurchaseOrders lists supplier orders: drafts, open ones waiting for delivery, or done.
func (svc *LoyaltyService) ListPurchaseOrders(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyListOrders).(dto.ListOrdersRequest)

	orders, err := model.ListOrders(c.Request.Context(), svc.DB, req.Status)
	if err != nil {
		svc.failInternal(c, "ListPurchaseOrders failed to list", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

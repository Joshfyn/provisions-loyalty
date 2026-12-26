package service

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/barcode"
	"provisions-loyalty/lib/pricing"
	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

func parseDate(s *string) *time.Time {
	if s == nil {
		return nil
	}
	// format already checked by the binding tag
	if d, err := time.Parse(time.DateOnly, *s); err == nil {
		return &d
	}
	return nil
}

func toUnknownItems(reqs []dto.UnknownItemRequest) []model.UnknownItem {
	items := make([]model.UnknownItem, len(reqs))
	for i, r := range reqs {
		items[i] = model.UnknownItem{
			Name:       r.Name,
			Barcode:    r.Barcode,
			UnitType:   pricing.UnitType(r.UnitType),
			Quantity:   r.Quantity,
			ExpiryDate: parseDate(r.ExpiryDate),
			Note:       r.Note,
		}
	}
	return items
}

// respondReceipt answers staff with what the delivery now holds, without costs, and whether the owner must check it.
func (svc *LoyaltyService) respondReceipt(c *gin.Context, status int, name string, id uuid.UUID) {
	po := model.PurchaseOrder{ID: id}
	if err := po.GetPurchaseOrder(c.Request.Context(), svc.DB); err != nil {
		svc.finishOrderChange(c, name, id, err)
		return
	}
	lines := make([]model.ReceivingLine, len(po.Lines))
	for i, l := range po.Lines {
		lines[i] = model.ReceivingLine{
			ID:               l.ID,
			SKU:              l.SKU,
			Name:             l.Name,
			UnitType:         l.UnitType,
			PackName:         l.PackName,
			PackQuantity:     l.PackQuantity,
			QuantityOrdered:  l.QuantityOrdered,
			QuantityReceived: l.QuantityReceived,
		}
	}
	c.JSON(status, gin.H{
		"id":           po.ID,
		"supplier":     po.Supplier,
		"status":       po.Status,
		"needs_review": po.NeedsReview,
		"lines":        lines,
	})
}

func (svc *LoyaltyService) failInternal(c *gin.Context, message string, err error) {
	svc.Logger.Errorf(c.Request, "%s: %v", message, err)
	respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
}

// GetReceivingOrders lists orders waiting for delivery, without costs.
func (svc *LoyaltyService) GetReceivingOrders(c *gin.Context) {
	orders, err := model.ListOpenOrders(c.Request.Context(), svc.DB)
	if err != nil {
		svc.failInternal(c, "GetReceivingOrders failed to list", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

// GetReceivingSuppliers lists supplier names for a delivery with no order.
func (svc *LoyaltyService) GetReceivingSuppliers(c *gin.Context) {
	suppliers, err := model.ListSupplierNames(c.Request.Context(), svc.DB)
	if err != nil {
		svc.failInternal(c, "GetReceivingSuppliers failed to list", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"suppliers": suppliers})
}

// SearchReceivingProducts finds products by a scanned barcode, or by words in the name or SKU.
func (svc *LoyaltyService) SearchReceivingProducts(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyProductSearch).(dto.ProductSearchRequest)

	gtin := ""
	if normalized, err := barcode.Normalize(req.Query); err == nil {
		gtin = normalized
	}
	products, err := model.SearchProducts(c.Request.Context(), svc.DB, req.Query, gtin)
	if err != nil {
		svc.failInternal(c, "SearchReceivingProducts failed to search", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"products": products})
}

// StaffReceiveOrder books a delivery against an order. More than ordered, and unknown items, flag it for the owner.
// A repeated idempotency key changes nothing.
func (svc *LoyaltyService) StaffReceiveOrder(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyStaffReceive).(dto.StaffReceiveRequest)
	ctx := c.Request.Context()
	by := staffID(c)

	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	if err := po.GetPurchaseOrder(ctx, svc.DB); err != nil {
		svc.finishOrderChange(c, "StaffReceiveOrder", po.ID, err)
		return
	}
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		claimed, err := po.ClaimEvent(ctx, tx, uuid.FromStringOrNil(req.IdempotencyKey), "receipt", by)
		if err != nil || !claimed {
			return err
		}
		if len(req.Lines) > 0 {
			if _, err := po.Receive(ctx, tx, toLineQuantities(req.Lines), true, by); err != nil {
				return err
			}
		} else if po.Status != "ordered" && po.Status != "part_received" {
			return model.ErrOrderNotReceivable
		}
		return po.AddUnknownItems(ctx, tx, by, toUnknownItems(req.UnknownItems))
	})
	if err != nil {
		svc.finishOrderChange(c, "StaffReceiveOrder", po.ID, err)
		return
	}
	svc.respondReceipt(c, http.StatusOK, "StaffReceiveOrder", po.ID)
}

// CreateUnplannedDelivery books a delivery that came with no order and flags it for the owner.
// Its idempotency key becomes its ID, so a resend changes nothing.
func (svc *LoyaltyService) CreateUnplannedDelivery(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyUnplannedDelivery).(dto.UnplannedDeliveryRequest)
	ctx := c.Request.Context()

	lines := make([]model.UnplannedLine, len(req.Lines))
	for i, l := range req.Lines {
		lines[i] = model.UnplannedLine{
			SKU:         l.SKU,
			PackName:    l.PackName,
			Quantity:    l.Quantity,
			BatchNumber: l.BatchNumber,
			ExpiryDate:  parseDate(l.ExpiryDate),
		}
	}
	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.IdempotencyKey), SupplierID: req.SupplierID, Reference: req.Reference}
	created := false
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		created, err = po.CreateUnplannedDelivery(ctx, tx, staffID(c), lines, toUnknownItems(req.UnknownItems))
		return err
	})
	if err != nil {
		svc.finishOrderChange(c, "CreateUnplannedDelivery", po.ID, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	svc.respondReceipt(c, status, "CreateUnplannedDelivery", po.ID)
}

// GetDeliveriesToCheck lists deliveries flagged for the owner, with costs.
func (svc *LoyaltyService) GetDeliveriesToCheck(c *gin.Context) {
	deliveries, err := model.ListDeliveriesToCheck(c.Request.Context(), svc.DB)
	if err != nil {
		svc.failInternal(c, "GetDeliveriesToCheck failed to list", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deliveries": deliveries})
}

// SetDeliveryCosts enters costs for lines that had none and updates each product's average cost.
func (svc *LoyaltyService) SetDeliveryCosts(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodySetLineCosts).(dto.SetLineCostsRequest)

	costs := make([]model.LineCost, len(req.Lines))
	for i, l := range req.Lines {
		costs[i] = model.LineCost{LineID: l.LineID, UnitCostKobo: l.UnitCostKobo}
	}
	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	svc.ownerDeliveryChange(c, "SetDeliveryCosts", &po, func(ctx context.Context, tx pgx.Tx) error {
		return po.SetLineCosts(ctx, tx, costs)
	})
}

// ResolveDeliveryItem links an unknown item to a product, which puts it into stock, or dismisses it.
func (svc *LoyaltyService) ResolveDeliveryItem(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyResolveUnknownItem).(dto.ResolveUnknownItemRequest)

	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	svc.ownerDeliveryChange(c, "ResolveDeliveryItem", &po, func(ctx context.Context, tx pgx.Tx) error {
		return po.ResolveUnknownItem(ctx, tx, req.ItemID, req.SKU)
	})
}

// ConfirmDelivery clears the flag once every cost is in and every unknown item is dealt with.
func (svc *LoyaltyService) ConfirmDelivery(c *gin.Context) {
	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(c.MustGet(middleware.ReqBodyOrderID).(string))}
	svc.ownerDeliveryChange(c, "ConfirmDelivery", &po, func(ctx context.Context, tx pgx.Tx) error {
		return po.ConfirmReview(ctx, tx)
	})
}

func (svc *LoyaltyService) ownerDeliveryChange(c *gin.Context, name string, po *model.PurchaseOrder, apply func(context.Context, pgx.Tx) error) {
	ctx := c.Request.Context()
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		return apply(ctx, tx)
	})
	svc.finishOrderChange(c, name, po.ID, err)
}

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"provisions-loyalty/lib/phone"
	"provisions-loyalty/lib/points"
	"provisions-loyalty/lib/pricing"
	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"
)

var errDuplicateSale = errors.New("sale already synced")

func (svc *LoyaltyService) SyncTransactions(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodySyncTransactions).(dto.SyncTransactionsRequest)
	device := c.MustGet(middleware.CtxDevice).(model.Device)
	deviceID := device.ID.String()
	now := time.Now()

	response := dto.SyncTransactionsResponse{
		Results: make([]dto.SyncResult, 0, len(req.Transactions)),
		Summary: dto.SyncSummary{Received: len(req.Transactions)},
	}
	for _, raw := range req.Transactions {
		result, err := svc.syncTransaction(c.Request.Context(), raw, deviceID, now)
		if err != nil {
			svc.Logger.Errorf(c.Request, "Error syncing transaction: %v", err)
			result = failed(rawIdempotencyKey(raw))
		}

		response.Results = append(response.Results, result)
		switch result.Status {
		case dto.SyncStatusCreated:
			response.Summary.Created++
		case dto.SyncStatusDuplicate:
			response.Summary.Duplicate++
		case dto.SyncStatusRejected:
			response.Summary.Rejected++
		case dto.SyncStatusFailed:
			response.Summary.Failed++
		}
	}

	c.JSON(http.StatusOK, response)
}

func (svc *LoyaltyService) syncTransaction(ctx context.Context, raw json.RawMessage, deviceID string, now time.Time) (dto.SyncResult, error) {
	var sale dto.SyncTransaction
	if err := json.Unmarshal(raw, &sale); err != nil {
		return rejected(rawIdempotencyKey(raw), dto.RejectValidation, "transaction payload is invalid", err.Error()), nil
	}
	if err := binding.Validator.ValidateStruct(&sale); err != nil {
		return rejected(rawIdempotencyKey(raw), dto.RejectValidation, "transaction payload is invalid", err.Error()), nil
	}
	key := &sale.IdempotencyKey

	txn := model.Transaction{IdempotencyKey: uuid.FromStringOrNil(sale.IdempotencyKey)}
	existing := model.Transaction{IdempotencyKey: txn.IdempotencyKey}
	err := existing.GetTransactionByIdempotencyKey(ctx, svc.DB)
	if err == nil {
		return svc.duplicate(ctx, txn.IdempotencyKey)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return dto.SyncResult{}, fmt.Errorf("get transaction failed: %w", err)
	}

	if sale.OccurredAt.After(now.Add(svc.MaxClockSkew)) {
		return rejected(key, dto.RejectFutureSale, "occurred_at is in the future; check the till clock", gin.H{
			"occurred_at": sale.OccurredAt,
			"server_time": now,
		}), nil
	}

	var customerPhone string
	if sale.CustomerPhone != nil && *sale.CustomerPhone != "" {
		customerPhone, err = phone.Normalize(*sale.CustomerPhone)
		if err != nil {
			return rejected(key, dto.RejectInvalidPhone, "customer_phone is not a valid phone number", nil), nil
		}
	}

	skus := make([]string, len(sale.Items))
	for i, item := range sale.Items {
		skus[i] = item.SKU
	}
	var product model.Product
	products, err := product.GetProductsBySKUs(ctx, svc.DB, skus)
	if err != nil {
		return dto.SyncResult{}, fmt.Errorf("get products failed: %w", err)
	}

	unknownSKUs := []string{}
	for _, sku := range skus {
		if _, ok := products[sku]; !ok {
			unknownSKUs = append(unknownSKUs, sku)
		}
	}
	if len(unknownSKUs) > 0 {
		return rejected(key, dto.RejectUnknownSKU, "one or more SKUs do not exist", gin.H{"skus": unknownSKUs}), nil
	}

	items := make([]model.TransactionItem, 0, len(sale.Items))
	var serverTotal int64
	for _, item := range sale.Items {
		lineTotal, err := pricing.LineTotalKobo(products[item.SKU].UnitType, item.QuantityOrGrams, item.UnitPriceKobo)
		if err != nil {
			return rejected(key, dto.RejectPricingFailure, err.Error(), gin.H{"sku": item.SKU}), nil
		}
		items = append(items, model.TransactionItem{
			ProductID:       products[item.SKU].ID,
			QuantityOrGrams: item.QuantityOrGrams,
			UnitPriceKobo:   item.UnitPriceKobo,
			LineTotalKobo:   lineTotal,
		})
		serverTotal += lineTotal
	}

	productIDs := make([]int64, len(items))
	for i, item := range items {
		productIDs[i] = item.ProductID
	}
	cataloguePrices, err := model.CataloguePricesAt(ctx, svc.DB, productIDs, sale.OccurredAt)
	if err != nil {
		return dto.SyncResult{}, fmt.Errorf("get catalogue prices failed: %w", err)
	}
	var warnings []dto.SyncWarning
	for i, item := range sale.Items {
		price, ok := cataloguePrices[items[i].ProductID]
		if !ok {
			continue
		}
		items[i].CataloguePriceKobo = &price
		if price != item.UnitPriceKobo {
			items[i].PriceMismatch = true
			warnings = append(warnings, dto.SyncWarning{Code: dto.WarnPriceMismatch, SKU: item.SKU, TillPriceKobo: item.UnitPriceKobo, CataloguePriceKobo: price})
		}
	}

	if serverTotal != sale.TotalAmountKobo {
		return rejected(key, dto.RejectTotalMismatch, "sum of line totals does not match total_amount_kobo", gin.H{
			"client_total_kobo": sale.TotalAmountKobo,
			"server_total_kobo": serverTotal,
		}), nil
	}

	txn.TotalAmountKobo = serverTotal
	txn.PaymentMethod = sale.PaymentMethod
	txn.DeviceID = &deviceID
	txn.OccurredAt = sale.OccurredAt

	var pointsAwarded int64
	err = pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		if customerPhone != "" {
			customer := model.Customer{PhoneNumber: customerPhone, FullName: sale.CustomerName}
			if _, err := customer.FindOrCreateCustomer(ctx, tx); err != nil {
				return fmt.Errorf("find or create customer failed: %w", err)
			}
			txn.CustomerID = &customer.ID
		}

		err := txn.CreateTransaction(ctx, tx)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDuplicateSale
		}
		if err != nil {
			return fmt.Errorf("create transaction failed: %w", err)
		}
		if err := txn.CreateTransactionItems(ctx, tx, items); err != nil {
			return fmt.Errorf("create transaction items failed: %w", err)
		}
		if err := model.CreateSaleMovements(ctx, tx, txn.ID); err != nil {
			return fmt.Errorf("create stock movements failed: %w", err)
		}

		if txn.CustomerID != nil {
			pointsAwarded = points.ForPurchase(serverTotal, svc.KoboPerPoint)
		}
		if pointsAwarded > 0 {
			entry := model.LoyaltyEntry{
				CustomerID:    *txn.CustomerID,
				TransactionID: txn.ID,
				PointsDelta:   pointsAwarded,
				Reason:        model.ReasonPurchase,
			}
			if err := entry.CreateLoyaltyEntry(ctx, tx); err != nil {
				return fmt.Errorf("create loyalty entry failed: %w", err)
			}
		}

		var balanceAfter *int64
		if txn.CustomerID != nil {
			balance, err := model.PointsBalance(ctx, tx, *txn.CustomerID)
			if err != nil {
				return fmt.Errorf("get points balance failed: %w", err)
			}
			balanceAfter = &balance
		}

		// queued in the same transaction, so a rolled-back sale leaves no event
		err = model.QueueTransactionCreated(ctx, tx, model.TransactionCreatedPayload{
			TransactionID:   txn.ID,
			CustomerID:      txn.CustomerID,
			TotalAmountKobo: serverTotal,
			PointsAwarded:   pointsAwarded,
			BalanceAfter:    balanceAfter,
		})
		if err != nil {
			return fmt.Errorf("queue outbox event failed: %w", err)
		}
		return nil
	})
	if errors.Is(err, errDuplicateSale) {
		return svc.duplicate(ctx, txn.IdempotencyKey)
	}
	if err != nil {
		return dto.SyncResult{}, err
	}

	created := accepted(dto.SyncStatusCreated, txn, pointsAwarded)
	created.Warnings = warnings
	return created, nil
}

func (svc *LoyaltyService) duplicate(ctx context.Context, key uuid.UUID) (dto.SyncResult, error) {
	existing := model.Transaction{IdempotencyKey: key}
	if err := existing.GetTransactionByIdempotencyKey(ctx, svc.DB); err != nil {
		return dto.SyncResult{}, fmt.Errorf("get transaction failed: %w", err)
	}
	purchasePoints, err := existing.GetPurchasePoints(ctx, svc.DB)
	if err != nil {
		return dto.SyncResult{}, fmt.Errorf("get purchase points failed: %w", err)
	}
	return accepted(dto.SyncStatusDuplicate, existing, purchasePoints), nil
}

func accepted(status dto.SyncStatus, txn model.Transaction, pointsAwarded int64) dto.SyncResult {
	key := txn.IdempotencyKey.String()
	return dto.SyncResult{
		IdempotencyKey: &key,
		Status:         status,
		Transaction:    &txn,
		PointsAwarded:  &pointsAwarded,
	}
}

func rejected(key *string, code, message string, details any) dto.SyncResult {
	return dto.SyncResult{
		IdempotencyKey: key,
		Status:         dto.SyncStatusRejected,
		Error:          &dto.SyncError{Code: code, Message: message, Details: details},
	}
}

func failed(key *string) dto.SyncResult {
	return dto.SyncResult{
		IdempotencyKey: key,
		Status:         dto.SyncStatusFailed,
		Error:          &dto.SyncError{Code: dto.FailInternal, Message: "sale could not be saved; send it again later"},
	}
}

func rawIdempotencyKey(raw json.RawMessage) *string {
	var partial struct {
		IdempotencyKey *string `json:"idempotency_key"`
	}
	if err := json.Unmarshal(raw, &partial); err != nil {
		return nil
	}
	return partial.IdempotencyKey
}

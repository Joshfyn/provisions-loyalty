package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"provisions-loyalty/engagement/model"
	"provisions-loyalty/lib/money"
	"provisions-loyalty/lib/pricing"
	"provisions-loyalty/lib/ratelimit"
	"provisions-loyalty/lib/sender"
	"provisions-loyalty/lib/weight"
	loyaltymodel "provisions-loyalty/loyalty/model"
)

// errCapped means the provider's send cap for this minute is used up.
var errCapped = errors.New("provider send cap reached")

// Run processes the outbox and sends messages until ctx ends, waiting between empty rounds.
func (svc *EngagementService) Run(ctx context.Context, every time.Duration) {
	for {
		handled, err := svc.RunOnce(ctx)
		if err != nil {
			svc.Logger.Errorf(nil, "Run failed a round: %v", err)
		}
		if handled > 0 && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// RunOnce turns new sale events into messages and sends one batch of due messages.
// It returns how many events and messages it handled. Several copies can run at once.
func (svc *EngagementService) RunOnce(ctx context.Context) (int, error) {
	if err := model.ReleaseStaleLeases(ctx, svc.DB); err != nil {
		return 0, err
	}
	queued, err := svc.queueMessages(ctx)
	if err != nil {
		return queued, err
	}

	due, err := model.ClaimDueMessages(ctx, svc.DB, svc.BatchSize, svc.Lease)
	if err != nil {
		return queued, err
	}
	for i := range due {
		if err := svc.deliver(ctx, &due[i]); err != nil {
			svc.Logger.WithField("messageID", due[i].ID).Errorf(nil, "RunOnce failed to save a send result: %v", err)
		}
	}
	return queued + len(due), nil
}

// queueMessages makes a receipt for each new sale by a customer who agreed to messages.
func (svc *EngagementService) queueMessages(ctx context.Context) (int, error) {
	var count int
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		events, err := model.ClaimOutboxEvents(ctx, tx, svc.BatchSize)
		if err != nil {
			return err
		}
		count = len(events)
		for _, ev := range events {
			if err := svc.queueMessage(ctx, tx, ev); err != nil {
				return err
			}
		}
		return nil
	})
	return count, err
}

func (svc *EngagementService) queueMessage(ctx context.Context, tx pgx.Tx, ev model.OutboxEvent) error {
	if ev.EventType == model.EventStockLow {
		if err := svc.queueStockAlert(ctx, tx, ev); err != nil {
			return err
		}
		return ev.MarkProcessed(ctx, tx)
	}
	if ev.CustomerID != nil {
		agreed, err := model.HasAnyConsent(ctx, tx, *ev.CustomerID)
		if err != nil {
			return err
		}
		if agreed {
			msg := model.Message{
				OutboxEventID: ev.ID,
				CustomerID:    ev.CustomerID,
				Kind:          model.KindReceipt,
				Body:          receiptText(ev),
			}
			if err := msg.CreateMessage(ctx, tx); err != nil {
				return err
			}
		}
	}
	return ev.MarkProcessed(ctx, tx)
}

// queueStockAlert makes the owner's low-stock message with the suggested order. With no owner number set, it makes none.
func (svc *EngagementService) queueStockAlert(ctx context.Context, tx pgx.Tx, ev model.OutboxEvent) error {
	if svc.OwnerPhone == "" {
		return nil
	}
	product, err := ev.GetProductLabel(ctx, tx)
	if err != nil {
		return err
	}
	suggestion, err := loyaltymodel.SuggestReorderFor(ctx, tx, ev.ProductID, time.Now())
	if err != nil {
		return err
	}
	msg := model.Message{
		OutboxEventID: ev.ID,
		ToOwner:       true,
		Kind:          model.KindStockLow,
		Body:          stockAlertText(product, ev, suggestion),
	}
	return msg.CreateMessage(ctx, tx)
}

// stockAlertText names the item, its stock against the reorder point, and what to order.
func stockAlertText(product model.ProductLabel, ev model.OutboxEvent, suggestion *loyaltymodel.ReorderSuggestion) string {
	amount := func(q int64) string {
		if product.UnitType == string(pricing.UnitTypeWeightGrams) {
			return weight.FormatKg(q)
		}
		return fmt.Sprintf("%d items", q)
	}
	text := fmt.Sprintf("Low stock: %s (%s) is at %s, below the reorder point of %s.",
		product.Name, product.SKU, amount(ev.Quantity), amount(ev.ReorderPoint))
	if suggestion == nil {
		return text
	}
	unit := "items"
	if suggestion.PackName != nil {
		unit = *suggestion.PackName
	}
	return text + fmt.Sprintf(" Suggested order: %d x %s from %s.", suggestion.Packs, unit, suggestion.Supplier)
}

// receiptText is the plain receipt until PL-16 adds templates.
func receiptText(ev model.OutboxEvent) string {
	text := "Thank you for shopping with us. Total: " + money.FormatNaira(ev.TotalAmountKobo) + "."
	if ev.PointsAwarded > 0 {
		text += fmt.Sprintf(" You earned %d points.", ev.PointsAwarded)
	}
	return text + " Reply STOP to stop messages."
}

type route struct {
	channel string
	sender  sender.ISender
	limiter ratelimit.ILimiter
}

// deliver tries WhatsApp, then SMS, on the channels the customer agreed to, and records each attempt.
func (svc *EngagementService) deliver(ctx context.Context, msg *model.Message) error {
	rcpt := model.Recipient{PhoneNumber: svc.OwnerPhone, WhatsApp: true, SMS: true}
	if !msg.ToOwner {
		var err error
		if rcpt, err = msg.GetRecipient(ctx, svc.DB); err != nil {
			return err
		}
	}
	if rcpt.PhoneNumber == "" {
		return msg.Finish(ctx, svc.DB, "skipped", "no owner number set")
	}
	var routes []route
	if rcpt.WhatsApp {
		routes = append(routes, route{model.ChannelWhatsApp, svc.WhatsApp, svc.WhatsAppLimiter})
	}
	if rcpt.SMS {
		routes = append(routes, route{model.ChannelSMS, svc.SMS, svc.SMSLimiter})
	}
	if len(routes) == 0 {
		return msg.Finish(ctx, svc.DB, "skipped", "no consent at send time")
	}

	var failures []string
	for _, rt := range routes {
		providerID, err := svc.send(ctx, rt, sender.Message{ID: msg.ID.String(), To: rcpt.PhoneNumber, Body: msg.Body})
		var capped *cappedError
		if errors.As(err, &capped) {
			return msg.Defer(ctx, svc.DB, time.Now().Add(capped.wait))
		}
		if recErr := msg.RecordAttempt(ctx, svc.DB, rt.channel, rt.sender.Provider(), providerID, err); recErr != nil {
			return recErr
		}
		if err == nil {
			return msg.MarkSent(ctx, svc.DB, rt.channel, rt.sender.Provider(), providerID)
		}
		svc.Logger.WithField("messageID", msg.ID).WithField("channel", rt.channel).Errorf(nil, "deliver send failed: %v", err)
		failures = append(failures, rt.channel+": "+err.Error())
	}

	lastError := strings.Join(failures, "; ")
	if msg.Attempts >= svc.MaxAttempts {
		return msg.Finish(ctx, svc.DB, "failed", lastError)
	}
	return msg.ScheduleRetry(ctx, svc.DB, time.Now().Add(svc.retryWait(msg.Attempts)), lastError)
}

type cappedError struct {
	wait time.Duration
}

func (e *cappedError) Error() string {
	return errCapped.Error()
}

// send checks the provider's cap, then sends. A cap check that fails lets the send through.
func (svc *EngagementService) send(ctx context.Context, rt route, msg sender.Message) (string, error) {
	if rt.limiter != nil {
		allowed, retryAfter, err := rt.limiter.Allow(ctx, rt.sender.Provider())
		if err != nil {
			svc.Logger.WithField("channel", rt.channel).Errorf(nil, "send cap check failed, sending anyway: %v", err)
		}
		if !allowed {
			return "", &cappedError{wait: time.Duration(retryAfter) * time.Second}
		}
	}
	return rt.sender.Send(ctx, msg)
}

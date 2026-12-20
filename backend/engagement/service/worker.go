package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"provisions-loyalty/engagement/model"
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
	var err error
	switch ev.EventType {
	case model.EventStockLow:
		err = svc.queueStockAlert(ctx, tx, ev)
	case model.EventTransactionCreated, model.EventTierReached, model.EventCampaignMessage:
		err = svc.queueCustomerMessages(ctx, tx, ev)
	}
	if err != nil {
		return err
	}
	return ev.MarkProcessed(ctx, tx)
}

// queueCustomerMessages makes the messages for a customer who agreed to them: a receipt, a reward when the
// sale passes a points threshold, and a name request when one is due; or a tier message.
func (svc *EngagementService) queueCustomerMessages(ctx context.Context, tx pgx.Tx, ev model.OutboxEvent) error {
	if ev.CustomerID == nil {
		return nil
	}
	if agreed, err := model.HasAnyConsent(ctx, tx, *ev.CustomerID); err != nil || !agreed {
		return err
	}

	var msgs []model.Message
	switch ev.EventType {
	case model.EventTierReached:
		msgs = append(msgs, tierMessage(ev))
	case model.EventCampaignMessage:
		if msg, ok := campaignMessage(ev); ok {
			msgs = append(msgs, msg)
		}
	default:
		var err error
		if msgs, err = svc.saleMessages(ctx, tx, ev); err != nil {
			return err
		}
	}
	for i := range msgs {
		if err := msgs[i].CreateMessage(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

func (svc *EngagementService) saleMessages(ctx context.Context, tx pgx.Tx, ev model.OutboxEvent) ([]model.Message, error) {
	items, err := ev.GetReceiptItems(ctx, tx)
	if err != nil {
		return nil, err
	}
	var balance int64
	if ev.BalanceAfter != nil {
		balance = *ev.BalanceAfter
	}
	msgs := []model.Message{receiptMessage(ev, items, balance)}

	if threshold := svc.passedThreshold(balance-ev.PointsAwarded, balance); threshold > 0 {
		isNew, err := model.ClaimRewardThreshold(ctx, tx, *ev.CustomerID, threshold)
		if err != nil {
			return nil, err
		}
		if isNew {
			msgs = append(msgs, rewardMessage(ev, threshold, balance))
		}
	}

	needsName, err := model.NeedsNameRequest(ctx, tx, *ev.CustomerID)
	if err != nil {
		return nil, err
	}
	if needsName {
		msgs = append(msgs, nameRequestMessage(ev, svc.nameBonus()))
	}
	return msgs, nil
}

// passedThreshold returns the highest multiple of RewardEveryPoints passed going from before to after, or 0.
func (svc *EngagementService) passedThreshold(before, after int64) int64 {
	every := svc.RewardEveryPoints
	if every <= 0 || after <= before || before < 0 {
		return 0
	}
	if after/every > before/every {
		return after / every * every
	}
	return 0
}

func (svc *EngagementService) nameBonus() int64 {
	if svc.NameBonusPoints <= 0 {
		return loyaltymodel.DefaultNameBonusPoints
	}
	return svc.NameBonusPoints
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
	text, params := stockAlertText(product, ev, suggestion)
	msg := message(ev, model.KindStockLow, TemplateStockLow, text, params...)
	msg.CustomerID, msg.ToOwner = nil, true
	return msg.CreateMessage(ctx, tx)
}

// stockAlertText names the item, its stock against the reorder point, and what to order,
// as plain text and as template values.
func stockAlertText(product model.ProductLabel, ev model.OutboxEvent, suggestion *loyaltymodel.ReorderSuggestion) (string, []string) {
	amount := func(q int64) string {
		if product.UnitType == string(pricing.UnitTypeWeightGrams) {
			return weight.FormatKg(q)
		}
		return fmt.Sprintf("%d items", q)
	}
	item := fmt.Sprintf("%s (%s)", product.Name, product.SKU)
	text := fmt.Sprintf("Low stock: %s is at %s, below the reorder point of %s.", item, amount(ev.Quantity), amount(ev.ReorderPoint))
	order := "No order is suggested."
	if suggestion != nil {
		unit := "items"
		if suggestion.PackName != nil {
			unit = *suggestion.PackName
		}
		order = fmt.Sprintf("Suggested order: %d x %s from %s.", suggestion.Packs, unit, suggestion.Supplier)
		text += " " + order
	}
	return text, []string{item, amount(ev.Quantity), amount(ev.ReorderPoint), order}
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
		out := sender.Message{ID: msg.ID.String(), To: rcpt.PhoneNumber, Body: msg.Body}
		if msg.TemplateName != nil && rt.channel == model.ChannelWhatsApp {
			out.Template = &sender.Template{Name: *msg.TemplateName, Params: msg.TemplateParams}
		}
		providerID, err := svc.send(ctx, rt, out)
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

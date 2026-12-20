package service

import (
	"fmt"
	"strings"

	"provisions-loyalty/engagement/model"
	"provisions-loyalty/lib/campaign"
	"provisions-loyalty/lib/money"
	"provisions-loyalty/lib/pricing"
	"provisions-loyalty/lib/weight"
)

// Approved WhatsApp template names. Their wording is in docs/API.md; register them with Meta as written.
const (
	TemplateReceipt     = "receipt_v1"
	TemplateNameRequest = "name_request_v1"
	TemplateReward      = "reward_v1"
	TemplateTierReached = "tier_reached_v1"
	TemplateStockLow    = "stock_low_v1"
)

const (
	// maxSMS is one SMS of plain letters. SMS texts use NGN, not ₦, which would cut this to 70.
	maxSMS = 160
	// maxTemplateParam keeps a template value well inside WhatsApp's limit.
	maxTemplateParam = 900
)

// message builds a queued message with its template and SMS text.
func message(ev model.OutboxEvent, kind, template, sms string, params ...string) model.Message {
	return model.Message{
		OutboxEventID:  ev.ID,
		CustomerID:     ev.CustomerID,
		Kind:           kind,
		Body:           sms,
		TemplateName:   &template,
		TemplateParams: params,
	}
}

// itemList writes lines as "2 x Maggi Star, 1.5 kg Chicken Laps".
func itemList(items []model.ReceiptItem) string {
	parts := make([]string, len(items))
	for i, it := range items {
		if it.UnitType == string(pricing.UnitTypeWeightGrams) {
			parts[i] = weight.FormatKg(it.QuantityOrGrams) + " " + it.Name
		} else {
			parts[i] = fmt.Sprintf("%d x %s", it.QuantityOrGrams, it.Name)
		}
	}
	return strings.Join(parts, ", ")
}

// fit shortens text to max characters, ending with "..." when cut.
func fit(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	if max <= 3 {
		return ""
	}
	return strings.TrimSpace(string(runes[:max-3])) + "..."
}

// receiptMessage lists the items, total, points earned and balance.
func receiptMessage(ev model.OutboxEvent, items []model.ReceiptItem, balance int64) model.Message {
	list := itemList(items)
	tail := fmt.Sprintf("Total %s. +%d pts, balance %d. Reply STOP to stop.", money.FormatNGN(ev.TotalAmountKobo), ev.PointsAwarded, balance)
	sms := tail
	if room := maxSMS - len([]rune(tail)) - len("Items: . "); room > 10 && list != "" {
		sms = "Items: " + fit(list, room) + ". " + tail
	}
	return message(ev, model.KindReceipt, TemplateReceipt, sms,
		fit(list, maxTemplateParam), money.FormatNaira(ev.TotalAmountKobo), fmt.Sprint(ev.PointsAwarded), fmt.Sprint(balance))
}

// nameRequestMessage asks a returning customer for their name.
func nameRequestMessage(ev model.OutboxEvent, bonus int64) model.Message {
	sms := fmt.Sprintf("Thanks for coming back! Reply with your name and get %d bonus points. Reply STOP to stop.", bonus)
	return message(ev, model.KindNameRequest, TemplateNameRequest, sms, fmt.Sprint(bonus))
}

// rewardMessage tells a customer they passed a points threshold.
func rewardMessage(ev model.OutboxEvent, threshold, balance int64) model.Message {
	sms := fmt.Sprintf("Well done! You passed %d points. Your balance is %d points. Reply STOP to stop.", threshold, balance)
	return message(ev, model.KindReward, TemplateReward, sms, fmt.Sprint(threshold), fmt.Sprint(balance))
}

// tierMessage tells a customer they reached a bulk-price tier.
func tierMessage(ev model.OutboxEvent) model.Message {
	sms := fmt.Sprintf("You are now a %s bulk customer. Ask at the till about your bulk prices. Reply STOP to stop.", ev.Tier)
	return message(ev, model.KindTierReached, TemplateTierReached, sms, ev.Tier)
}

// campaignMessage is an approved marketing message the owner sent to a segment. Unknown templates send nothing.
func campaignMessage(ev model.OutboxEvent) (model.Message, bool) {
	t, ok := campaign.Templates[ev.Template]
	if !ok {
		return model.Message{}, false
	}
	return message(ev, model.KindCampaign, ev.Template, t.SMS), true
}

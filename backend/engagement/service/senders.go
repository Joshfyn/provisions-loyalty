package service

import (
	"errors"
	"fmt"

	"provisions-loyalty/lib/sender"
)

// ErrConsoleInProduction stops production from starting with a sender that only prints or simulates.
var ErrConsoleInProduction = errors.New("console and simulator senders are not allowed when ENV=prod")

// ErrMissingSenderKey is returned when a real provider is chosen without its keys.
var ErrMissingSenderKey = errors.New("sender key is missing")

// SenderConfig chooses and configures the WhatsApp and SMS providers.
type SenderConfig struct {
	Production         bool
	WhatsAppProvider   string
	SMSProvider        string
	MetaToken          string
	MetaPhoneNumberID  string
	TermiiAPIKey       string
	TermiiSenderID     string
	MetaAppSecret      string
	TermiiWebhookToken string
}

// BuildSenders returns the WhatsApp and SMS senders for the config.
func BuildSenders(cfg SenderConfig) (sender.ISender, sender.ISender, error) {
	whatsApp, err := buildWhatsApp(cfg)
	if err != nil {
		return nil, nil, err
	}
	sms, err := buildSMS(cfg)
	if err != nil {
		return nil, nil, err
	}
	return whatsApp, sms, nil
}

func buildWhatsApp(cfg SenderConfig) (sender.ISender, error) {
	switch cfg.WhatsAppProvider {
	case "", sender.ProviderConsole:
		if cfg.Production {
			return nil, ErrConsoleInProduction
		}
		return sender.NewConsole("whatsapp"), nil
	case sender.ProviderSimulator:
		if cfg.Production {
			return nil, ErrConsoleInProduction
		}
		return sender.NewSimulator("whatsapp"), nil
	case sender.ProviderMeta:
		if cfg.MetaToken == "" || cfg.MetaPhoneNumberID == "" || cfg.MetaAppSecret == "" {
			return nil, fmt.Errorf("%w: set META_TOKEN, META_PHONE_NUMBER_ID and META_APP_SECRET", ErrMissingSenderKey)
		}
		return sender.NewWhatsApp(cfg.MetaToken, cfg.MetaPhoneNumberID), nil
	}
	return nil, fmt.Errorf("unknown WHATSAPP_PROVIDER %q", cfg.WhatsAppProvider)
}

func buildSMS(cfg SenderConfig) (sender.ISender, error) {
	switch cfg.SMSProvider {
	case "", sender.ProviderConsole:
		if cfg.Production {
			return nil, ErrConsoleInProduction
		}
		return sender.NewConsole("sms"), nil
	case sender.ProviderSimulator:
		if cfg.Production {
			return nil, ErrConsoleInProduction
		}
		return sender.NewSimulator("sms"), nil
	case sender.ProviderTermii:
		if cfg.TermiiAPIKey == "" || cfg.TermiiSenderID == "" || cfg.TermiiWebhookToken == "" {
			return nil, fmt.Errorf("%w: set TERMII_API_KEY, TERMII_SENDER_ID and TERMII_WEBHOOK_SECRET", ErrMissingSenderKey)
		}
		return sender.NewTermii(cfg.TermiiAPIKey, cfg.TermiiSenderID), nil
	}
	return nil, fmt.Errorf("unknown SMS_PROVIDER %q", cfg.SMSProvider)
}

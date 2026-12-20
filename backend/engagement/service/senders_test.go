package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"provisions-loyalty/lib/sender"
)

func TestBuildSenders(t *testing.T) {
	real := SenderConfig{
		WhatsAppProvider:   "meta",
		SMSProvider:        "termii",
		MetaToken:          "token-1",
		MetaPhoneNumberID:  "phone-id-1",
		MetaAppSecret:      "app-secret",
		TermiiAPIKey:       "key-1",
		TermiiSenderID:     "SampleShop",
		TermiiWebhookToken: "sms-secret",
	}
	tests := []struct {
		name     string
		args     func() SenderConfig
		expected error
		provider string
	}{
		{name: "console senders run locally", args: func() SenderConfig { return SenderConfig{} }, provider: sender.ProviderConsole},
		{name: "production refuses the console WhatsApp sender", args: func() SenderConfig { cfg := real; cfg.Production = true; cfg.WhatsAppProvider = "console"; return cfg }, expected: ErrConsoleInProduction},
		{name: "production refuses the console SMS sender", args: func() SenderConfig { cfg := real; cfg.Production = true; cfg.SMSProvider = ""; return cfg }, expected: ErrConsoleInProduction},
		{name: "production refuses the simulator", args: func() SenderConfig {
			cfg := real
			cfg.Production = true
			cfg.WhatsAppProvider = "simulator"
			return cfg
		}, expected: ErrConsoleInProduction},
		{name: "production starts with real providers", args: func() SenderConfig { cfg := real; cfg.Production = true; return cfg }, provider: sender.ProviderMeta},
		{name: "a real provider needs its keys", args: func() SenderConfig { cfg := real; cfg.MetaToken = ""; return cfg }, expected: ErrMissingSenderKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			whatsApp, _, err := BuildSenders(tt.args())
			assert.ErrorIs(t, err, tt.expected)
			if tt.provider != "" {
				assert.Equal(t, tt.provider, whatsApp.Provider())
			}
		})
	}
}

package dto

// SetConsentRequest is the body for recording a customer's choice on one channel.
type SetConsentRequest struct {
	PhoneNumber string  `json:"-"`
	Channel     string  `json:"channel" binding:"required,oneof=whatsapp sms"`
	Granted     *bool   `json:"granted" binding:"required"`
	Note        *string `json:"note" binding:"omitempty,max=200"`
}

// InboundMessageRequest is a customer's reply passed on from a messaging provider.
type InboundMessageRequest struct {
	ProviderMessageID string `json:"provider_message_id" binding:"required,max=128"`
	Channel           string `json:"channel" binding:"required,oneof=whatsapp sms"`
	From              string `json:"from" binding:"required,max=32"`
	Text              string `json:"text" binding:"max=4096"`
}

package dto

// MetaWebhook is the part of a WhatsApp Cloud API webhook this service reads.
type MetaWebhook struct {
	Entry []struct {
		Changes []struct {
			Value struct {
				Statuses []struct {
					ID     string `json:"id"`
					Status string `json:"status"`
				} `json:"statuses"`
				Messages []struct {
					ID   string `json:"id"`
					From string `json:"from"`
					Type string `json:"type"`
					Text struct {
						Body string `json:"body"`
					} `json:"text"`
				} `json:"messages"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// TermiiReport is a Termii delivery report.
type TermiiReport struct {
	MessageID string `json:"message_id"`
	Status    string `json:"status"`
}

// MetaVerifyRequest is Meta's GET handshake when the webhook is set up.
type MetaVerifyRequest struct {
	Mode        string `form:"hub.mode"`
	VerifyToken string `form:"hub.verify_token"`
	Challenge   string `form:"hub.challenge"`
}

// SimulatorReplyRequest is a reply typed on the simulator page, as if the customer sent it.
type SimulatorReplyRequest struct {
	Channel string `json:"channel" binding:"required,oneof=whatsapp sms"`
	Phone   string `json:"phone" binding:"required,max=32"`
	Text    string `json:"text" binding:"required,max=4096"`
}

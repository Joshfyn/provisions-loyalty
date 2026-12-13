package sender

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

// MetaGraphURL is the WhatsApp Cloud API address.
const MetaGraphURL = "https://graph.facebook.com/v21.0"

type whatsApp struct {
	cfg           config
	token         string
	phoneNumberID string
}

// NewWhatsApp returns a WhatsApp Cloud API sender for the business phone number ID.
func NewWhatsApp(token, phoneNumberID string, opts ...Option) ISender {
	return &whatsApp{cfg: newConfig(MetaGraphURL, opts), token: token, phoneNumberID: phoneNumberID}
}

type whatsAppRequest struct {
	MessagingProduct string `json:"messaging_product"`
	To               string `json:"to"`
	Type             string `json:"type"`
	Text             struct {
		Body string `json:"body"`
	} `json:"text"`
}

type whatsAppResponse struct {
	Messages []struct {
		ID string `json:"id"`
	} `json:"messages"`
	Error *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// Send posts a text message.
func (wa *whatsApp) Send(ctx context.Context, msg Message) (string, error) {
	body := whatsAppRequest{MessagingProduct: "whatsapp", To: digitsOnly(msg.To), Type: "text"}
	body.Text.Body = msg.Body
	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/%s/messages", wa.cfg.baseURL, wa.phoneNumberID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+wa.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := wa.cfg.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: meta request failed", ErrProvider)
	}
	defer resp.Body.Close()

	var rst whatsAppResponse
	_ = json.NewDecoder(resp.Body).Decode(&rst)
	if resp.StatusCode != http.StatusOK || len(rst.Messages) == 0 {
		code := ""
		if rst.Error != nil {
			code = strconv.Itoa(rst.Error.Code)
		}
		return "", providerError(ProviderMeta, resp.StatusCode, code)
	}
	return rst.Messages[0].ID, nil
}

// Provider is meta.
func (wa *whatsApp) Provider() string {
	return ProviderMeta
}

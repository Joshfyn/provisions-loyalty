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

// templateLanguage is the language the templates are approved in.
const templateLanguage = "en"

type whatsAppRequest struct {
	MessagingProduct string            `json:"messaging_product"`
	To               string            `json:"to"`
	Type             string            `json:"type"`
	Text             *whatsAppText     `json:"text,omitempty"`
	Template         *whatsAppTemplate `json:"template,omitempty"`
}

type whatsAppText struct {
	Body string `json:"body"`
}

type whatsAppTemplate struct {
	Name     string `json:"name"`
	Language struct {
		Code string `json:"code"`
	} `json:"language"`
	Components []whatsAppComponent `json:"components,omitempty"`
}

type whatsAppComponent struct {
	Type       string              `json:"type"`
	Parameters []whatsAppParameter `json:"parameters"`
}

type whatsAppParameter struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// newWhatsAppRequest sends the template when there is one, and plain text otherwise.
func newWhatsAppRequest(msg Message) whatsAppRequest {
	req := whatsAppRequest{MessagingProduct: "whatsapp", To: digitsOnly(msg.To)}
	if msg.Template == nil {
		req.Type = "text"
		req.Text = &whatsAppText{Body: msg.Body}
		return req
	}
	tpl := &whatsAppTemplate{Name: msg.Template.Name}
	tpl.Language.Code = templateLanguage
	if len(msg.Template.Params) > 0 {
		body := whatsAppComponent{Type: "body"}
		for _, p := range msg.Template.Params {
			body.Parameters = append(body.Parameters, whatsAppParameter{Type: "text", Text: p})
		}
		tpl.Components = []whatsAppComponent{body}
	}
	req.Type = "template"
	req.Template = tpl
	return req
}

type whatsAppResponse struct {
	Messages []struct {
		ID string `json:"id"`
	} `json:"messages"`
	Error *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// Send posts a template message, or a text message when no template is set.
func (wa *whatsApp) Send(ctx context.Context, msg Message) (string, error) {
	payload, err := json.Marshal(newWhatsAppRequest(msg))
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

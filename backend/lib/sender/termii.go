package sender

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// TermiiURL is the Termii API address.
const TermiiURL = "https://api.ng.termii.com"

type termii struct {
	cfg      config
	apiKey   string
	senderID string
}

// NewTermii returns a Termii SMS sender using the approved sender ID.
func NewTermii(apiKey, senderID string, opts ...Option) ISender {
	return &termii{cfg: newConfig(TermiiURL, opts), apiKey: apiKey, senderID: senderID}
}

type termiiRequest struct {
	To      string `json:"to"`
	From    string `json:"from"`
	SMS     string `json:"sms"`
	Type    string `json:"type"`
	Channel string `json:"channel"`
	APIKey  string `json:"api_key"`
}

type termiiResponse struct {
	MessageID string `json:"message_id"`
	Code      string `json:"code"`
}

// Send posts a plain SMS on the generic route.
func (tm *termii) Send(ctx context.Context, msg Message) (string, error) {
	payload, err := json.Marshal(termiiRequest{
		To:      digitsOnly(msg.To),
		From:    tm.senderID,
		SMS:     msg.Body,
		Type:    "plain",
		Channel: "generic",
		APIKey:  tm.apiKey,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tm.cfg.baseURL+"/api/sms/send", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := tm.cfg.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: termii request failed", ErrProvider)
	}
	defer resp.Body.Close()

	var rst termiiResponse
	_ = json.NewDecoder(resp.Body).Decode(&rst)
	if resp.StatusCode != http.StatusOK || rst.MessageID == "" {
		return "", providerError(ProviderTermii, resp.StatusCode, rst.Code)
	}
	return rst.MessageID, nil
}

// Provider is termii.
func (tm *termii) Provider() string {
	return ProviderTermii
}

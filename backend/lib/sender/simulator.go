package sender

import (
	"context"
	"sync"
	"time"

	"github.com/gofrs/uuid"
)

// ProviderSimulator names the local stand-in for WhatsApp and SMS.
const ProviderSimulator = "simulator"

// simulatorKeep is how many recent messages the simulator shows.
const simulatorKeep = 300

// SimulatedMessage is one message the simulator "sent", as a phone would show it.
type SimulatedMessage struct {
	ProviderMessageID string    `json:"provider_message_id"`
	MessageID         string    `json:"message_id"`
	Channel           string    `json:"channel"`
	To                string    `json:"to"`
	Body              string    `json:"body"`
	Template          *Template `json:"template,omitempty"`
	SentAt            time.Time `json:"sent_at"`
}

// Simulator stands in for WhatsApp or SMS on a computer with no provider account. It keeps the messages it
// is given in memory for the simulator page, and calls OnSent so the service can report them delivered.
// It holds phone numbers to show them on that local page, and never logs them.
type Simulator struct {
	channel string
	mu      sync.Mutex
	sent    []SimulatedMessage
	// OnSent runs after each send with the provider message ID.
	OnSent func(providerMessageID string)
}

// NewSimulator returns a simulator for one channel, whatsapp or sms.
func NewSimulator(channel string) *Simulator {
	return &Simulator{channel: channel}
}

// Send keeps the message and returns a new provider message ID.
func (s *Simulator) Send(_ context.Context, msg Message) (string, error) {
	id := "sim." + uuid.Must(uuid.NewV4()).String()
	s.mu.Lock()
	s.sent = append(s.sent, SimulatedMessage{
		ProviderMessageID: id,
		MessageID:         msg.ID,
		Channel:           s.channel,
		To:                msg.To,
		Body:              msg.Body,
		Template:          msg.Template,
		SentAt:            time.Now(),
	})
	if len(s.sent) > simulatorKeep {
		s.sent = s.sent[len(s.sent)-simulatorKeep:]
	}
	onSent := s.OnSent
	s.mu.Unlock()
	if onSent != nil {
		onSent(id)
	}
	return id, nil
}

// Provider is simulator.
func (s *Simulator) Provider() string {
	return ProviderSimulator
}

// Messages returns the kept messages, newest last.
func (s *Simulator) Messages() []SimulatedMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SimulatedMessage(nil), s.sent...)
}

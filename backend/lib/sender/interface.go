//go:generate mockery --quiet --name=ISender --output=mocks --filename=sender.go

package sender

import "context"

// Template is an approved WhatsApp template and the values for its {{1}}, {{2}}, ... slots.
type Template struct {
	Name   string
	Params []string
}

// Message is one message to send. To is an E.164 phone number. Body is the plain text, used for SMS;
// WhatsApp sends Template instead when it is set.
type Message struct {
	ID       string
	To       string
	Body     string
	Template *Template
}

// ISender sends messages through one provider on one channel.
type ISender interface {
	// Send delivers the message and returns the provider's message ID.
	Send(ctx context.Context, msg Message) (string, error)
	// Provider names the provider, such as console, meta or termii.
	Provider() string
}

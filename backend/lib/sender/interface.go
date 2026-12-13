//go:generate mockery --quiet --name=ISender --output=mocks --filename=sender.go

package sender

import "context"

// Message is one text to send. To is an E.164 phone number.
type Message struct {
	ID   string
	To   string
	Body string
}

// ISender sends messages through one provider on one channel.
type ISender interface {
	// Send delivers the message and returns the provider's message ID.
	Send(ctx context.Context, msg Message) (string, error)
	// Provider names the provider, such as console, meta or termii.
	Provider() string
}

package sender

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/gofrs/uuid"
)

type console struct {
	channel string
	out     io.Writer
}

// NewConsole returns a sender that prints messages instead of sending them, for running locally.
// It prints the message ID and text, never the phone number.
func NewConsole(channel string) ISender {
	return &console{channel: channel, out: os.Stdout}
}

// Send prints the message.
func (cs *console) Send(_ context.Context, msg Message) (string, error) {
	fmt.Fprintf(cs.out, "[console %s] message %s: %s\n", cs.channel, msg.ID, msg.Body)
	return "console-" + uuid.Must(uuid.NewV4()).String(), nil
}

// Provider is console.
func (cs *console) Provider() string {
	return ProviderConsole
}

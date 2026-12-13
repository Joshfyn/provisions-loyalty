package clog

import (
	"context"
	"io"
	"net/http"
	"os"

	"github.com/evalphobia/logrus_sentry"
	"github.com/getsentry/raven-go"
	"github.com/sirupsen/logrus"
)

const (
	ServerNameKey = "server_name"
	RequestIDKey  = "requestID"
)

type requestIDContextKey struct{}

// WithRequestID returns a context that carries the request ID for log lines.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDContextKey{}, id)
}

// RequestID returns the request ID in the context, or "" when there is none.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDContextKey{}).(string)
	return id
}

type Clog struct {
	ec     *logrus.Entry
	logrus *logrus.Entry
	raven  *raven.Client
}

func (c *Clog) WithField(key string, value any) *Clog {
	return &Clog{ec: c.ec.WithField(key, value), logrus: c.logrus, raven: c.raven}
}

func (c *Clog) WithFields(fields logrus.Fields) *Clog {
	return &Clog{ec: c.ec.WithFields(fields), logrus: c.logrus, raven: c.raven}
}

// forRequest adds the method and request ID. The path is left out because it can hold a phone number.
func (c *Clog) forRequest(r *http.Request) *logrus.Entry {
	entry := c.ec
	if r != nil {
		entry = entry.WithField("method", r.Method)
		if id := RequestID(r.Context()); id != "" {
			entry = entry.WithField(RequestIDKey, id)
		}
	}
	return entry
}

func (c *Clog) Errorf(r *http.Request, format string, args ...any) {
	c.forRequest(r).Errorf(format, args...)
}

// Infof logs an info line for the request.
func (c *Clog) Infof(r *http.Request, format string, args ...any) {
	c.forRequest(r).Infof(format, args...)
}

// SetOutput sends log lines to w instead of stdout.
func (c *Clog) SetOutput(w io.Writer) {
	c.logrus.Logger.SetOutput(w)
}

func MustNew(serviceName, dsn string) *Clog {
	l := logrus.New()
	l.Out = os.Stdout

	l.SetFormatter(&logrus.TextFormatter{
		DisableQuote:     true,
		DisableSorting:   true,
		QuoteEmptyFields: true,
	})

	clog := &Clog{logrus: logrus.NewEntry(l)}

	if serviceName != "" {
		clog.logrus = l.WithField(ServerNameKey, serviceName)
	}

	if dsn != "" {
		client, err := raven.New(dsn)
		if err != nil {
			panic(err)
		}
		hook, err := logrus_sentry.NewAsyncWithClientSentryHook(client, logrus.AllLevels)
		if err != nil {
			panic(err)
		}
		hook.StacktraceConfiguration.Enable = true
		l.Hooks.Add(hook)
		clog.raven = client
	}
	clog.ec = clog.logrus.Dup()

	return clog
}

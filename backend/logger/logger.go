package clog

import (
	"net/http"
	"os"

	"github.com/evalphobia/logrus_sentry"
	"github.com/getsentry/raven-go"
	"github.com/sirupsen/logrus"
)

const (
	ServerNameKey = "server_name"
)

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

func (c *Clog) Errorf(r *http.Request, format string, args ...any) {
	entry := c.ec
	if r != nil {
		entry = entry.WithField("method", r.Method)
	}
	entry.Errorf(format, args...)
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

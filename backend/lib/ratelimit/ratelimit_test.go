package ratelimit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDecide(t *testing.T) {
	type args struct {
		count, perMinute int64
		second           int
	}
	type expected struct {
		allowed    bool
		retryAfter int
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "under the limit", args: args{count: 2, perMinute: 2, second: 10}, expected: expected{allowed: true}},
		{name: "over the limit waits for the next minute", args: args{count: 3, perMinute: 2, second: 10}, expected: expected{retryAfter: 50}},
		{name: "last second of the minute", args: args{count: 3, perMinute: 2, second: 59}, expected: expected{retryAfter: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, 12, 13, 10, 0, tt.args.second, 0, time.UTC)
			allowed, retryAfter := decide(tt.args.count, tt.args.perMinute, now)
			assert.Equal(t, tt.expected.allowed, allowed)
			assert.Equal(t, tt.expected.retryAfter, retryAfter)
		})
	}
}

func TestNew(t *testing.T) {
	t.Run("no URL turns limiting off", func(t *testing.T) {
		l, err := New("")
		assert.NoError(t, err)
		assert.Nil(t, l)
	})

	t.Run("bad URL is refused", func(t *testing.T) {
		_, err := New("not-a-url")
		assert.Error(t, err)
	})
}

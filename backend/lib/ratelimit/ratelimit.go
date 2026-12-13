package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	DefaultPerMinute = 300
	redisTimeout     = 200 * time.Millisecond
	bucketTTL        = 2 * time.Minute
)

// Option sets an optional limiter setting.
type Option func(*limiter)

// WithPerMinute sets how many requests each key may make in one minute.
func WithPerMinute(n int64) Option {
	return func(l *limiter) { l.perMinute = n }
}

type limiter struct {
	client    *redis.Client
	perMinute int64
}

// New returns a Redis-backed limiter, or nil when redisURL is empty, which turns rate limiting off.
func New(redisURL string, opts ...Option) (ILimiter, error) {
	if redisURL == "" {
		return nil, nil
	}
	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}
	redisOpts.DialTimeout = redisTimeout
	redisOpts.ReadTimeout = redisTimeout
	redisOpts.WriteTimeout = redisTimeout
	redisOpts.MaxRetries = 0

	l := &limiter{client: redis.NewClient(redisOpts), perMinute: DefaultPerMinute}
	for _, opt := range opts {
		opt(l)
	}
	return l, nil
}

// Allow counts one request for key in the current minute.
func (l *limiter) Allow(ctx context.Context, key string) (bool, int, error) {
	now := time.Now()
	bucket := fmt.Sprintf("ratelimit:%s:%d", key, now.Unix()/60)

	pipe := l.client.TxPipeline()
	count := pipe.Incr(ctx, bucket)
	pipe.Expire(ctx, bucket, bucketTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return true, 0, err
	}
	allowed, retryAfter := decide(count.Val(), l.perMinute, now)
	return allowed, retryAfter, nil
}

// decide says whether the count is within the limit and, if not, the seconds left in the minute.
func decide(count, perMinute int64, now time.Time) (bool, int) {
	if count > perMinute {
		return false, 60 - int(now.Unix()%60)
	}
	return true, 0
}

package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	client    *redis.Client
	perMinute int64
}

// New returns nil when redisURL is empty, which turns rate limiting off.
func New(redisURL string, perMinute int64) (*Limiter, error) {
	if redisURL == "" {
		return nil, nil
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}
	opts.DialTimeout = 200 * time.Millisecond
	opts.ReadTimeout = 200 * time.Millisecond
	opts.WriteTimeout = 200 * time.Millisecond
	opts.MaxRetries = 0
	return &Limiter{client: redis.NewClient(opts), perMinute: perMinute}, nil
}

// Allow counts one request for key in the current minute. It returns an error when Redis
// can't be reached; callers let the request through in that case.
func (l *Limiter) Allow(ctx context.Context, key string) (bool, int, error) {
	now := time.Now()
	bucket := fmt.Sprintf("ratelimit:%s:%d", key, now.Unix()/60)

	pipe := l.client.TxPipeline()
	count := pipe.Incr(ctx, bucket)
	pipe.Expire(ctx, bucket, 2*time.Minute)
	if _, err := pipe.Exec(ctx); err != nil {
		return true, 0, err
	}
	if count.Val() > l.perMinute {
		return false, 60 - int(now.Unix()%60), nil
	}
	return true, 0, nil
}

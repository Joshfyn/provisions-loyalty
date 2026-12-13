//go:generate mockery --quiet --name=ILimiter --output=mocks --filename=limiter.go

package ratelimit

import "context"

// ILimiter counts requests per key and says when a key is over its limit.
type ILimiter interface {
	// Allow counts one request for key. When it is over the limit it returns false and the seconds to wait.
	// An error means the store can't be reached, and callers let the request through.
	Allow(ctx context.Context, key string) (bool, int, error)
}

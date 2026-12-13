package service

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"provisions-loyalty/lib/ratelimit"
	"provisions-loyalty/lib/sender"
	clog "provisions-loyalty/logger"
)

// ServiceName is used for the port variable ENGAGEMENT_SERVICE_PORT and in logs.
const ServiceName = "engagement"

// Defaults for the sending worker.
const (
	DefaultBatchSize   = 50
	DefaultMaxAttempts = 5
	DefaultRetryBase   = 30 * time.Second
	DefaultLease       = 2 * time.Minute
	DefaultRewardEvery = 500
	maxRetryWait       = time.Hour
)

// EngagementService sends queued customer messages and takes provider webhooks.
type EngagementService struct {
	DB     *pgxpool.Pool
	Logger clog.Clog

	WhatsApp sender.ISender
	SMS      sender.ISender
	// WhatsAppLimiter and SMSLimiter cap sends per provider. Nil means no cap.
	WhatsAppLimiter ratelimit.ILimiter
	SMSLimiter      ratelimit.ILimiter

	// OwnerPhone gets stock alerts, in E.164. Empty means no alerts are sent.
	OwnerPhone string
	// RewardEveryPoints sends a message each time a balance passes a multiple of it. Zero turns rewards off.
	RewardEveryPoints int64
	// NameBonusPoints are given once for answering a name request.
	NameBonusPoints int64

	MetaAppSecret   string
	MetaVerifyToken string
	TermiiSecret    string

	BatchSize   int
	MaxAttempts int
	RetryBase   time.Duration
	Lease       time.Duration
}

// retryWait doubles the wait after each attempt, up to an hour.
func (svc *EngagementService) retryWait(attempts int) time.Duration {
	wait := svc.RetryBase
	for i := 1; i < attempts && wait < maxRetryWait; i++ {
		wait *= 2
	}
	return min(wait, maxRetryWait)
}

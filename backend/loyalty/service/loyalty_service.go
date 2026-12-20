package service

import (
	"time"

	"provisions-loyalty/lib/ratelimit"
	clog "provisions-loyalty/logger"
	"provisions-loyalty/loyalty/model"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ServiceName = "loyalty"
)

type LoyaltyService struct {
	DB          *pgxpool.Pool
	Limiter     ratelimit.ILimiter
	SegmentRule model.SegmentRule
	BulkTiers   []model.BulkTier
	// OwnerPasswordHash is the owner's login, made by the owner-password command. Empty turns login off.
	OwnerPasswordHash string
	Logger            clog.Clog
	KoboPerPoint      int64
	MaxClockSkew      time.Duration
}

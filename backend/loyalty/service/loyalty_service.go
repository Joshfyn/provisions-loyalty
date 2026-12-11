package service

import (
	"time"

	clog "provisions-loyalty/logger"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ServiceName = "loyalty"
)

type LoyaltyService struct {
	DB           *pgxpool.Pool
	Logger       clog.Clog
	KoboPerPoint int64
	MaxClockSkew time.Duration
}

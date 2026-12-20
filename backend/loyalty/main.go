package main

import (
	"context"
	"log"
	"os"
	"time"

	"provisions-loyalty/lib"
	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/migrate"
	"provisions-loyalty/lib/points"
	"provisions-loyalty/lib/ratelimit"
	clog "provisions-loyalty/logger"
	"provisions-loyalty/loyalty/model"
	"provisions-loyalty/loyalty/service"

	"github.com/gin-gonic/gin"
)

func main() {
	pool := db.ConnectToDB()
	if err := migrate.CheckUpToDate(context.Background(), pool, lib.GetMigrationsDir()); err != nil {
		log.Fatal(err)
	}

	limiter, err := ratelimit.New(os.Getenv("REDIS_URL"), ratelimit.WithPerMinute(int64(lib.GetEnvInt("RATE_LIMIT_PER_MINUTE", ratelimit.DefaultPerMinute))))
	if err != nil {
		log.Fatal(err)
	}

	bulkTiers, err := model.ParseBulkTiers(os.Getenv("BULK_TIERS"))
	if err != nil {
		log.Fatal(err)
	}

	loyaltyService := service.LoyaltyService{
		DB:                pool,
		Limiter:           limiter,
		Logger:            *clog.MustNew(service.ServiceName, os.Getenv("SENTRY_DSN")),
		SegmentRule:       segmentRule(),
		BulkTiers:         bulkTiers,
		OwnerPasswordHash: os.Getenv("OWNER_PASSWORD_HASH"),
		KoboPerPoint:      int64(lib.GetEnvInt("LOYALTY_KOBO_PER_POINT", points.DefaultKoboPerPoint)),
		MaxClockSkew:      time.Duration(lib.GetEnvInt("SYNC_MAX_CLOCK_SKEW_SECONDS", 300)) * time.Second,
	}

	gin.SetMode(gin.ReleaseMode)
	panic(service.NewLoyaltyRouter(&loyaltyService).Run(lib.GetServiceHostWithPort(service.ServiceName)))
}

// segmentRule reads the commercial thresholds, falling back to the defaults.
func segmentRule() model.SegmentRule {
	return model.SegmentRule{
		CommercialMinAvgBasketKobo: int64(lib.GetEnvInt("SEGMENT_COMMERCIAL_MIN_AVG_BASKET_KOBO", int(model.DefaultSegmentRule.CommercialMinAvgBasketKobo))),
		CommercialMinAvgGrams:      int64(lib.GetEnvInt("SEGMENT_COMMERCIAL_MIN_AVG_GRAMS", int(model.DefaultSegmentRule.CommercialMinAvgGrams))),
	}
}

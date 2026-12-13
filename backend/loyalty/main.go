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
	clog "provisions-loyalty/logger"
	"provisions-loyalty/loyalty/service"

	"github.com/gin-gonic/gin"
)

func main() {
	pool := db.ConnectToDB()
	if err := migrate.CheckUpToDate(context.Background(), pool, lib.GetMigrationsDir()); err != nil {
		log.Fatal(err)
	}

	loyaltyService := service.LoyaltyService{
		DB:           pool,
		Logger:       *clog.MustNew(service.ServiceName, os.Getenv("SENTRY_DSN")),
		KoboPerPoint: int64(lib.GetEnvInt("LOYALTY_KOBO_PER_POINT", points.DefaultKoboPerPoint)),
		MaxClockSkew: time.Duration(lib.GetEnvInt("SYNC_MAX_CLOCK_SKEW_SECONDS", 300)) * time.Second,
	}

	gin.SetMode(gin.ReleaseMode)
	panic(service.NewLoyaltyRouter(&loyaltyService).Run(lib.GetServiceHostWithPort(service.ServiceName)))
}

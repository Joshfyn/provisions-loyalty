package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/engagement/service"
	"provisions-loyalty/lib"
	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/migrate"
	"provisions-loyalty/lib/phone"
	"provisions-loyalty/lib/ratelimit"
	clog "provisions-loyalty/logger"
	loyaltymodel "provisions-loyalty/loyalty/model"
)

func main() {
	pool := db.ConnectToDB()
	if err := migrate.CheckUpToDate(context.Background(), pool, lib.GetMigrationsDir()); err != nil {
		log.Fatal(err)
	}

	whatsApp, sms, err := service.BuildSenders(service.SenderConfig{
		Production:         lib.IsProduction(),
		WhatsAppProvider:   os.Getenv("WHATSAPP_PROVIDER"),
		SMSProvider:        os.Getenv("SMS_PROVIDER"),
		MetaToken:          os.Getenv("META_TOKEN"),
		MetaPhoneNumberID:  os.Getenv("META_PHONE_NUMBER_ID"),
		MetaAppSecret:      os.Getenv("META_APP_SECRET"),
		TermiiAPIKey:       os.Getenv("TERMII_API_KEY"),
		TermiiSenderID:     os.Getenv("TERMII_SENDER_ID"),
		TermiiWebhookToken: os.Getenv("TERMII_WEBHOOK_SECRET"),
	})
	if err != nil {
		log.Fatal(err)
	}

	redisURL := os.Getenv("REDIS_URL")
	whatsAppLimiter, err := ratelimit.New(redisURL, ratelimit.WithPerMinute(int64(lib.GetEnvInt("WHATSAPP_PER_MINUTE", 60))))
	if err != nil {
		log.Fatal(err)
	}
	smsLimiter, err := ratelimit.New(redisURL, ratelimit.WithPerMinute(int64(lib.GetEnvInt("SMS_PER_MINUTE", 60))))
	if err != nil {
		log.Fatal(err)
	}

	ownerPhone := ""
	if raw := os.Getenv("OWNER_WHATSAPP_NUMBER"); raw != "" {
		if ownerPhone, err = phone.Normalize(raw); err != nil {
			log.Fatal("OWNER_WHATSAPP_NUMBER is not a valid phone number")
		}
	}

	svc := service.EngagementService{
		DB:                pool,
		Logger:            *clog.MustNew(service.ServiceName, os.Getenv("SENTRY_DSN")),
		WhatsApp:          whatsApp,
		SMS:               sms,
		WhatsAppLimiter:   whatsAppLimiter,
		SMSLimiter:        smsLimiter,
		OwnerPhone:        ownerPhone,
		RewardEveryPoints: int64(lib.GetEnvInt("REWARD_EVERY_POINTS", service.DefaultRewardEvery)),
		NameBonusPoints:   int64(lib.GetEnvInt("NAME_BONUS_POINTS", loyaltymodel.DefaultNameBonusPoints)),
		MetaAppSecret:     os.Getenv("META_APP_SECRET"),
		MetaVerifyToken:   os.Getenv("META_VERIFY_TOKEN"),
		TermiiSecret:      os.Getenv("TERMII_WEBHOOK_SECRET"),
		BatchSize:         lib.GetEnvInt("ENGAGEMENT_BATCH_SIZE", service.DefaultBatchSize),
		MaxAttempts:       lib.GetEnvInt("ENGAGEMENT_MAX_ATTEMPTS", service.DefaultMaxAttempts),
		RetryBase:         service.DefaultRetryBase,
		Lease:             service.DefaultLease,
	}

	go svc.Run(context.Background(), time.Duration(lib.GetEnvInt("ENGAGEMENT_POLL_SECONDS", 5))*time.Second)

	gin.SetMode(gin.ReleaseMode)
	panic(service.NewEngagementRouter(&svc).Run(lib.GetServiceHostWithPort(service.ServiceName)))
}

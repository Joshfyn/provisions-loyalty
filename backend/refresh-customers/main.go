package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib"
	"provisions-loyalty/lib/db"
	"provisions-loyalty/loyalty/model"
)

// main runs the nightly customer refresh once. Schedule it with cron, for example at 02:00 Lagos time.
func main() {
	pool := db.ConnectToDB()
	defer pool.Close()

	rule := model.SegmentRule{
		CommercialMinAvgBasketKobo: int64(lib.GetEnvInt("SEGMENT_COMMERCIAL_MIN_AVG_BASKET_KOBO", int(model.DefaultSegmentRule.CommercialMinAvgBasketKobo))),
		CommercialMinAvgGrams:      int64(lib.GetEnvInt("SEGMENT_COMMERCIAL_MIN_AVG_GRAMS", int(model.DefaultSegmentRule.CommercialMinAvgGrams))),
	}
	ctx := context.Background()
	var changed int64
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		changed, err = model.RefreshAndClassify(ctx, tx, time.Now(), rule)
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("customers refreshed, %d changed segment\n", changed)
}

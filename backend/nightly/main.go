package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib"
	"provisions-loyalty/lib/db"
	"provisions-loyalty/loyalty/model"
)

// main runs the nightly jobs once: customer stats and segments, then reorder suggestions.
// Schedule it with cron, for example at 02:00 Lagos time.
func main() {
	pool := db.ConnectToDB()
	defer pool.Close()

	rule := model.SegmentRule{
		CommercialMinAvgBasketKobo: int64(lib.GetEnvInt("SEGMENT_COMMERCIAL_MIN_AVG_BASKET_KOBO", int(model.DefaultSegmentRule.CommercialMinAvgBasketKobo))),
		CommercialMinAvgGrams:      int64(lib.GetEnvInt("SEGMENT_COMMERCIAL_MIN_AVG_GRAMS", int(model.DefaultSegmentRule.CommercialMinAvgGrams))),
	}
	tiers, err := model.ParseBulkTiers(os.Getenv("BULK_TIERS"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now()
	var changed, suggestions int64
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		if changed, err = model.RefreshAndClassify(ctx, tx, now, rule, tiers); err != nil {
			return err
		}
		suggestions, err = model.BuildReorderSuggestions(ctx, tx, now)
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("customers refreshed, %d changed segment; %d reorder suggestions\n", changed, suggestions)
}

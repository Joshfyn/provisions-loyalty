package points

const DefaultKoboPerPoint = 10000

func ForPurchase(totalKobo, koboPerPoint int64) int64 {
	if totalKobo <= 0 || koboPerPoint <= 0 {
		return 0
	}
	return totalKobo / koboPerPoint
}

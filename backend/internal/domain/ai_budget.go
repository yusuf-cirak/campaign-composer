package domain

import "time"

// AIBudget is the money for AI calls on one day (UTC). The row holds the sum of all calls, and the
// statement that adds to it keeps the sum below the daily limit. A value in Go is the part of one call.
type AIBudget struct {
	Day         time.Time
	ReservedUSD float64
	SpentUSD    float64
}

// Settled adds the real price of the call, which takes the place of the reserved one.
func (b AIBudget) Settled(costUSD float64) AIBudget {
	b.SpentUSD = costUSD
	return b
}

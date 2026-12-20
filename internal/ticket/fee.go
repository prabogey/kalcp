package ticket

import (
	"fmt"

	"github.com/prabogey/kalcp/internal/kalshi"
)

// estimate assumes one fill at the user limit. It is never a fee ceiling.
func estimate(schedule kalshi.FeeSchedule, p, quantity int64) string {
	model, multiplier, source := schedule.Model, schedule.Multiplier, schedule.Source
	if (model != "quadratic" && model != "quadratic_with_maker_fees") || dollars(multiplier.String()) != unit {
		return "Fee unknown — unsupported fee type or multiplier."
	}

	// 0.07 * quantity * P * (1-P), expressed in $0.0001. For a single
	// whole-quantity fill, cost is already aligned to that grid. Ceiling
	// first at $0.000001 then at $0.0001 equals a single ceiling here.
	denom := 100 * unit
	fee := (7*quantity*p*(unit-p) + denom - 1) / denom
	premium := p * quantity
	centTotal := (premium + fee + 99) / 100 * 100
	return fmt.Sprintf("Estimated fee %s (direct member), estimated total %s. "+
		"At whole-cent balance precision, fee %s and total %s.\n"+
		"Assumes one taker fill at the limit, %s %s, M=1, 7%% × quantity × P × (1−P). "+
		"Excludes broker fees. Maker and split fills may differ.",
		money(fee), money(premium+fee), money(centTotal-premium), money(centTotal), source, model)
}

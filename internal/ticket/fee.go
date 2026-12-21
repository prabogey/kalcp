package ticket

import "github.com/prabogey/kalcp/internal/kalshi"

// Fee distinguishes an unknown fee from an estimate at each balance precision.
type Fee struct {
	UnknownReason string `json:"unknown_reason,omitempty"`
	Source        string `json:"source,omitempty"`
	Model         string `json:"model,omitempty"`
	Assumptions   string `json:"assumptions,omitempty"`
	DirectFee     string `json:"direct_fee,omitempty"`
	DirectTotal   string `json:"direct_total,omitempty"`
	CentFee       string `json:"whole_cent_fee,omitempty"`
	CentTotal     string `json:"whole_cent_total,omitempty"`
}

// estimate assumes one fill at the user limit. It is never a fee ceiling.
func estimate(schedule kalshi.FeeSchedule, p, quantity int64) *Fee {
	model := schedule.Model
	if (model != "quadratic" && model != "quadratic_with_maker_fees") || dollars(schedule.Multiplier.String()) != unit {
		return &Fee{UnknownReason: "Unsupported fee type or multiplier."}
	}

	// 0.07 * quantity * P * (1-P), expressed in $0.0001. For a single
	// whole-quantity fill, cost is already aligned to that grid. Ceiling
	// first at $0.000001 then at $0.0001 equals a single ceiling here.
	denom := 100 * unit
	fee := (7*quantity*p*(unit-p) + denom - 1) / denom
	premium := p * quantity
	centTotal := (premium + fee + 99) / 100 * 100
	return &Fee{
		Source: schedule.Source, Model: model,
		Assumptions: "Assumes one taker fill at the limit, M=1, 7% × quantity × P × (1−P). " +
			"Excludes broker fees. Maker and split fills may differ.",
		DirectFee: amount(fee), DirectTotal: amount(premium + fee),
		CentFee: amount(centTotal - premium), CentTotal: amount(centTotal),
	}
}

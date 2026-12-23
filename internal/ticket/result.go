package ticket

import (
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
)

// Result describes a manual review, including blocked requests. Dollar values
// are decimal strings. No premium or fee is implied when the fields are absent.
type Result struct {
	Notice         string      `json:"notice"`
	Status         string      `json:"status"`
	Reason         string      `json:"reason,omitempty"`
	Markets        []Market    `json:"markets,omitempty"`
	RetrievedAt    time.Time   `json:"retrieved_at,omitzero"`
	Side           string      `json:"side,omitempty"`
	Limit          string      `json:"limit,omitempty"`
	AskNotice      string      `json:"ask_notice,omitempty"`
	Quantity       int64       `json:"quantity,omitempty"`
	PremiumBudget  string      `json:"premium_budget,omitempty"`
	Unallocated    string      `json:"unallocated_premium,omitempty"`
	Cap            string      `json:"all_in_cap,omitempty"`
	InvalidCap     bool        `json:"invalid_cap,omitempty"`
	Increment      string      `json:"increment,omitempty"`
	MaximumPremium string      `json:"maximum_premium,omitempty"`
	FeeNotice      string      `json:"fee_notice,omitempty"`
	Fee            *Fee        `json:"fee,omitempty"`
	IfWon          *Settlement `json:"if_won,omitempty"`
}

// Settlement describes a ready draft if the purchased side pays $1 per contract.
// Net profits are absent when the matching total costs are unknown.
type Settlement struct {
	Assumption      string `json:"assumption"`
	PotentialPayout string `json:"potential_payout"`
	DirectNetProfit string `json:"direct_net_profit,omitempty"`
	CentNetProfit   string `json:"whole_cent_net_profit,omitempty"`
}

// Market retains verified contract details without copying quote fields into a draft.
type Market struct {
	Ticker        string        `json:"ticker"`
	Event         string        `json:"event_ticker"`
	EventURL      string        `json:"event_url,omitempty"`
	Title         string        `json:"title"`
	Yes           string        `json:"yes_sub_title,omitempty"`
	No            string        `json:"no_sub_title,omitempty"`
	Status        string        `json:"status"`
	Close         time.Time     `json:"close_time"`
	CanCloseEarly bool          `json:"can_close_early"`
	Rules         string        `json:"rules_primary"`
	Secondary     string        `json:"rules_secondary,omitempty"`
	Early         string        `json:"early_close_condition,omitempty"`
	Ranges        []kalshi.Band `json:"price_ranges"`
}

func contract(m kalshi.Market) Market {
	return Market{
		Ticker: m.Ticker, Event: m.Event, EventURL: "https://kalshi.com/events/" + strings.ToLower(m.Event),
		Title: m.Title, Yes: m.Yes, No: m.No, Status: m.Status, Close: m.Close.UTC(), CanCloseEarly: m.CanCloseEarly,
		Rules: m.Rules, Secondary: m.Secondary, Early: m.Early, Ranges: m.Ranges,
	}
}

// Fail closed. Retain recognizable user terms, never echo arbitrary input on errors.
func initialResult(a Request) Result {
	r := Result{Notice: Notice, Status: "blocked"}
	if a.Quantity >= 1 && a.Quantity <= MaxQuantity {
		r.Quantity = a.Quantity
	}
	if a.Side == "yes" || a.Side == "no" {
		r.Side = a.Side
	}
	if decimal.MatchString(a.Limit) {
		r.Limit = a.Limit
	}
	if a.PremiumBudget != nil && decimal.MatchString(*a.PremiumBudget) {
		r.PremiumBudget = *a.PremiumBudget
	}
	if a.Cap != nil {
		if decimal.MatchString(*a.Cap) {
			r.Cap = *a.Cap
		} else {
			r.InvalidCap = true
		}
	}
	return r
}

func (r Result) blocked(reason string) Result {
	r.Reason = reason
	return r
}

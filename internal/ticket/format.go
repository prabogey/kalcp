package ticket

import (
	"fmt"
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/present"
)

// Markdown renders the review without fetching data or recalculating money.
func (r Result) Markdown() string {
	var b strings.Builder
	b.WriteString(r.Notice + "\n")
	if r.Status == "ready" {
		b.WriteString("READY for manual review")
	} else {
		b.WriteString("BLOCKED — " + r.Reason)
	}
	if r.Cap != "" {
		fmt.Fprintf(&b, "\n\n**All-in cap** $%s", r.Cap)
	} else if r.InvalidCap {
		b.WriteString("\n\n**All-in cap** Invalid amount")
	}
	if r.PremiumBudget != "" {
		fmt.Fprintf(&b, "\n\n**Premium budget** $%s", r.PremiumBudget)
		if r.Unallocated != "" {
			fmt.Fprintf(&b, " · $%s unallocated", r.Unallocated)
		}
	}
	if r.AskNotice != "" {
		fmt.Fprintf(&b, "\n\n%s", r.AskNotice)
	}
	if r.MaximumPremium != "" && len(r.Markets) == 1 {
		fmt.Fprintf(&b, "\n\n### Buy %s limit · `%s`\n\n", strings.ToUpper(r.Side), r.Markets[0].Ticker)
		fmt.Fprintf(&b, "%d contracts at $%s each · Price increment $%s", r.Quantity, r.Limit, r.Increment)
		fmt.Fprintf(&b, "\n\n**Maximum premium before fees $%s**", r.MaximumPremium)
		fmt.Fprintf(&b, "\n\n%s", r.FeeNotice)
		if r.Fee != nil {
			r.Fee.write(&b)
		}
		if r.IfWon != nil {
			r.IfWon.write(&b)
		}
	} else if r.Side != "" && r.Limit != "" && r.Quantity > 0 {
		fmt.Fprintf(&b, "\n\n**Requested terms** Buy %s · %d contracts · Limit $%s each",
			strings.ToUpper(r.Side), r.Quantity, r.Limit)
	}
	for _, m := range r.Markets {
		m.write(&b)
	}
	if !r.RetrievedAt.IsZero() {
		fmt.Fprintf(&b, "\n\nMarket retrieved %s.", r.RetrievedAt.Format(time.RFC3339))
	}
	return b.String()
}

func (w Settlement) write(b *strings.Builder) {
	fmt.Fprintf(b, "\n\n**Potential payout $%s** · **Estimated net profit** ", w.PotentialPayout)
	if w.DirectNetProfit == "" || w.CentNetProfit == "" {
		b.WriteString("unknown")
	} else {
		fmt.Fprintf(b, "%s (direct member) or %s (whole cent)", profitLabel(w.DirectNetProfit), profitLabel(w.CentNetProfit))
	}
	fmt.Fprintf(b, "\n\n%s", w.Assumption)
}

func profitLabel(value string) string {
	if magnitude, negative := strings.CutPrefix(value, "-"); negative {
		return "-$" + magnitude
	}
	return "$" + value
}

func (f Fee) write(b *strings.Builder) {
	if f.UnknownReason != "" {
		fmt.Fprintf(b, "\n\n**Fee unknown · Total unknown** — %s", f.UnknownReason)
		return
	}
	b.WriteString("\n\n| Balance precision | Estimated fee | Estimated total |\n| --- | ---: | ---: |")
	fmt.Fprintf(b, "\n| Direct member | $%s | $%s |", f.DirectFee, f.DirectTotal)
	fmt.Fprintf(b, "\n| Whole cent | $%s | $%s |", f.CentFee, f.CentTotal)
	fmt.Fprintf(b, "\n\n%s · %s. %s", present.Text(f.Source), present.Text(f.Model), f.Assumptions)
}

func (m Market) write(b *strings.Builder) {
	title := present.Text(m.Title)
	if title == "" {
		title = "Contract"
	}
	fmt.Fprintf(b, "\n\n### %s\n\n`%s` · %s", title, m.Ticker, present.Text(m.Status))
	if m.Yes == m.No && m.Yes != "" {
		fmt.Fprintf(b, "\n\n**Outcome** %s", present.Text(m.Yes))
	} else {
		if m.Yes != "" {
			fmt.Fprintf(b, "\n\n**Yes** %s", present.Text(m.Yes))
		}
		if m.No != "" {
			fmt.Fprintf(b, "\n\n**No** %s", present.Text(m.No))
		}
	}
	fmt.Fprintf(b, "\n\nScheduled close %s", m.Close.Format(time.RFC3339))
	if m.CanCloseEarly {
		b.WriteString(" · May close early")
	}
	if m.Early != "" {
		fmt.Fprintf(b, "\n\n**Early close** %s", present.Text(m.Early))
	}
	fmt.Fprintf(b, "\n\n**Rules** %s", present.Text(m.Rules))
	if m.Secondary != "" {
		fmt.Fprintf(b, "\n\n**Additional rules** %s", present.Text(m.Secondary))
	}
	if len(m.Ranges) > 0 {
		b.WriteString("\n\n**Price bands (USD)**")
		for _, band := range m.Ranges {
			fmt.Fprintf(b, "\n- %s–%s in steps of %s", present.Text(band.Start), present.Text(band.End), present.Text(band.Step))
		}
	}
	if m.EventURL != "" {
		fmt.Fprintf(b, "\n\n[Open the event on Kalshi](%s) and select the exact ticker manually.", m.EventURL)
	}
}

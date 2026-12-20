package ticket

import (
	"fmt"
	"strings"
	"time"

	"github.com/prabogey/kalcp/internal/kalshi"
)

func describe(m kalshi.Market) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s | %s", m.Ticker, m.Title)
	if m.Yes == m.No && m.Yes != "" {
		fmt.Fprintf(&b, " | %s", m.Yes)
	} else if m.Yes != "" || m.No != "" {
		fmt.Fprintf(&b, " | Yes %q | No %q", m.Yes, m.No)
	}
	fmt.Fprintf(&b, "\n%s | scheduled close %s", m.Status, m.Close.UTC().Format(time.RFC3339))
	if m.CanCloseEarly {
		b.WriteString(" | may close early")
	}
	fmt.Fprintf(&b, "\nRules — %s", m.Rules)
	if m.Secondary != "" {
		fmt.Fprintf(&b, "\n%s", m.Secondary)
	}
	if m.Early != "" {
		fmt.Fprintf(&b, "\nEarly close — %s", m.Early)
	}
	b.WriteString("\nPrice bands (USD)")
	for _, r := range m.Ranges {
		fmt.Fprintf(&b, " [%s–%s step %s]", r.Start, r.End, r.Step)
	}
	fmt.Fprintf(&b, "\nhttps://kalshi.com/events/%s (event only, select the ticker and enter manually)", strings.ToLower(m.Event))
	return b.String()
}

package ticket

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/prabogey/kalcp/internal/kalshi"
)

const unit int64 = 10000

var decimal = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,4})?$`)

// Parse nonnegative dollar strings into units of $0.0001. Never round.
func dollars(s string) int64 {
	if !decimal.MatchString(s) {
		return -1
	}
	whole, frac, _ := strings.Cut(s, ".")
	v, _ := strconv.ParseInt(whole+frac+strings.Repeat("0", 4-len(frac)), 10, 64)
	return v
}

func money(v int64) string {
	if v%100 == 0 {
		return fmt.Sprintf("$%d.%02d", v/unit, v%unit/100)
	}
	return strings.TrimSuffix(fmt.Sprintf("$%d.%04d", v/unit, v%unit), "0")
}

// Require a complete grid. Shared boundaries must be ticks on both bands.
// For a No buy the corresponding Yes price must also be representable.
func tick(m kalshi.Market, price int64, side string) int64 {
	var previous, step int64
	var complement bool
	for _, b := range m.Ranges {
		lo, hi, s := dollars(b.Start), dollars(b.End), dollars(b.Step)
		if lo != previous || hi <= lo || hi > unit || s <= 0 || (hi-lo)%s != 0 {
			return 0
		}
		onGrid := func(p int64) bool { return p >= lo && p <= hi && (p-lo)%s == 0 }
		if onGrid(price) {
			step = s
		}
		if onGrid(unit - price) {
			complement = true
		}
		previous = hi
	}
	if previous != unit || price <= 0 || price >= unit || (side == "no" && !complement) {
		return 0
	}
	return step
}

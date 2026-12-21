package marketdata

import (
	"strings"
	"unicode"

	"github.com/prabogey/kalcp/internal/kalshi"
)

// NFL winner contracts often use locations instead of team nicknames. Scope
// this vocabulary to that series so unrelated markets retain their meaning.
var footballLocations = map[string]string{
	"cardinals": "arizona", "falcons": "atlanta", "ravens": "baltimore", "bills": "buffalo",
	"panthers": "carolina", "bears": "chicago", "bengals": "cincinnati", "browns": "cleveland",
	"cowboys": "dallas", "broncos": "denver", "lions": "detroit", "packers": "green bay",
	"texans": "houston", "colts": "indianapolis", "jaguars": "jacksonville", "chiefs": "kansas city",
	"raiders": "las vegas", "chargers": "los angeles c", "rams": "los angeles r", "dolphins": "miami",
	"vikings": "minnesota", "patriots": "new england", "saints": "new orleans", "giants": "new york g",
	"jets": "new york j", "eagles": "philadelphia", "steelers": "pittsburgh", "49ers": "san francisco",
	"seahawks": "seattle", "buccaneers": "tampa bay", "titans": "tennessee", "commanders": "washington",
}

func searchSeries(query, series string) string {
	if series != "" {
		return series
	}
	if strings.Count(query, "-") >= 2 && kalshi.ValidTicker(query) {
		prefix, _, _ := strings.Cut(query, "-")
		return prefix
	}
	teams := make(map[string]bool)
	for _, term := range searchWords(query, "") {
		if term == "nfl" || term == "mnf" {
			return "KXNFLGAME"
		}
		if footballLocations[term] != "" {
			teams[term] = true
		}
	}
	if len(teams) >= 2 {
		return "KXNFLGAME"
	}
	return ""
}

func searchWords(phrase, series string) []string {
	words := strings.FieldsFunc(strings.ToLower(phrase), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	var terms []string
	for _, word := range words {
		switch word {
		case "a", "an", "and", "at", "for", "in", "is", "of", "on", "the", "to", "v", "vs", "versus", "who", "will", "win", "wins", "winner", "game":
			continue
		}
		if series == "KXNFLGAME" {
			switch word {
			case "nfl", "mnf", "football", "moneyline", "line", "pro", "tonight", "today", "tomorrow", "monday", "night":
				continue
			}
			if location := footballLocations[word]; location != "" {
				terms = append(terms, strings.Fields(location)...)
				continue
			}
		}
		terms = append(terms, word)
	}
	return terms
}

// Package marketdata provides read-only market discovery and lookup operations.
package marketdata

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/present"
)

const maxSearchPages = 4

// SearchSource supplies verified events and nested markets in a single page.
type SearchSource interface {
	Events(ctx context.Context, series, cursor string) (kalshi.EventPage, error)
}

type SearchRequest struct {
	Query        string `json:"query" jsonschema:"Short phrase using teams or subject keywords, or an exact ticker. Prefer canonical team locations."`
	SeriesTicker string `json:"series_ticker,omitempty" jsonschema:"Narrow to a series, for example KXNFLGAME for pro football game winners."`
	Limit        int    `json:"limit,omitempty" jsonschema:"Number of candidates to show, 1 to 20. Default 5."`
}

type Candidate struct {
	Ticker        string `json:"ticker"`
	EventTicker   string `json:"event_ticker"`
	EventTitle    string `json:"event_title"`
	EventSubtitle string `json:"event_subtitle,omitempty"`
	CloseTime     string `json:"close_time,omitempty"`
	Title         string `json:"title"`
	Outcome       string `json:"outcome"`
	Status        string `json:"status"`
}

type SearchResult struct {
	SeriesTicker  string      `json:"series_ticker,omitempty"`
	EventsScanned int         `json:"events_scanned"`
	Candidates    []Candidate `json:"candidates"`
	Partial       bool        `json:"partial"`
	MatchesFound  int         `json:"matches_found"`
}

// Search ranks candidates across a bounded number of pages, keeping the phrase
// local. It never chooses a contract or recovers from an unverifiable page by
// returning earlier results.
func Search(ctx context.Context, src SearchSource, req SearchRequest) (SearchResult, error) {
	if req.Limit == 0 {
		req.Limit = 5
	}
	if req.Limit < 1 || req.Limit > 20 || (req.SeriesTicker != "" && !kalshi.ValidTicker(req.SeriesTicker)) {
		return SearchResult{}, errors.New("use an exact series ticker and a limit from 1 to 20")
	}
	if !utf8.ValidString(req.Query) || utf8.RuneCountInString(req.Query) > 160 || strings.IndexFunc(req.Query, unicode.IsControl) >= 0 {
		return SearchResult{}, errors.New("supply a single search phrase of up to 160 characters")
	}
	query := strings.TrimSpace(req.Query)
	series := searchSeries(query, req.SeriesTicker)
	terms := searchWords(query, series)
	if len(terms) == 0 {
		return SearchResult{}, errors.New("include a team, topic or exact ticker in the search phrase")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	result := SearchResult{SeriesTicker: series, Candidates: []Candidate{}}
	scores := make(map[string]int)
	seen := make(map[string]bool)
	cursor := ""
	for range maxSearchPages {
		if err := ctx.Err(); err != nil {
			return SearchResult{}, err
		}
		page, err := src.Events(ctx, series, cursor)
		if err != nil {
			return SearchResult{}, readFailure(err, "could not verify open events, narrow the series and retry")
		}
		result.EventsScanned += len(page.Events)
		for _, event := range page.Events {
			result.Candidates = append(result.Candidates, searchMatches(event, terms, query, scores)...)
		}
		cursor = page.Cursor
		if cursor == "" {
			break
		}
		if seen[cursor] {
			return SearchResult{}, errors.New("repeated event cursor, retry the search")
		}
		seen[cursor] = true
	}
	if err := ctx.Err(); err != nil {
		return SearchResult{}, err
	}
	result.Partial = cursor != ""
	slices.SortFunc(result.Candidates, func(a, b Candidate) int {
		if diff := scores[b.Ticker] - scores[a.Ticker]; diff != 0 {
			return diff
		}
		return strings.Compare(a.Ticker, b.Ticker)
	})
	if len(result.Candidates) > 0 && strings.EqualFold(result.Candidates[0].Ticker, query) {
		result.Candidates = result.Candidates[:1]
	}
	result.MatchesFound = len(result.Candidates)
	result.Candidates = result.Candidates[:min(req.Limit, result.MatchesFound)]
	return result, nil
}

// Match all significant terms across the event and its outcomes. A direct
// outcome match outranks a name mentioned only in the parent matchup.
func searchMatches(e kalshi.SearchEvent, terms []string, query string, scores map[string]int) []Candidate {
	event := searchWords(e.Title+" "+e.Subtitle+" "+e.Ticker, e.Series)
	// A two-team event can name only the sport in the event title. Allow
	// a matchup phrase to match both teams without mixing larger fields.
	if len(e.Markets) == 2 && len(terms) > 1 {
		for _, m := range e.Markets {
			event = append(event, searchWords(m.Yes, e.Series)...)
		}
	}
	var candidates []Candidate
	for _, m := range e.Markets {
		if m.Status != "active" || m.Kind != "binary" || m.Result != "" || scores[m.Ticker] != 0 {
			continue
		}
		words := searchWords(m.Title+" "+m.Yes+" "+m.No+" "+m.Ticker, e.Series)
		score := 1
		for _, term := range terms {
			if slices.Contains(words, term) {
				score++
			} else if !slices.Contains(event, term) {
				score = 0
				break
			}
		}
		if strings.EqualFold(m.Ticker, query) {
			score = len(terms) + 2
		}
		if score == 0 {
			continue
		}
		outcome := m.Yes
		if strings.TrimSpace(outcome) == "" {
			outcome = m.Title
		}
		if strings.TrimSpace(outcome) == "" {
			continue
		}
		candidate := Candidate{
			Ticker: m.Ticker, EventTicker: e.Ticker, EventTitle: e.Title, EventSubtitle: e.Subtitle,
			Title: m.Title, Outcome: outcome, Status: m.Status,
		}
		if !m.Close.IsZero() {
			candidate.CloseTime = m.Close.UTC().Format(time.RFC3339)
		}
		scores[m.Ticker] = score
		candidates = append(candidates, candidate)
	}
	return candidates
}

func (r SearchResult) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "**%d of %d matching contracts** across %d open events", len(r.Candidates), r.MatchesFound, r.EventsScanned)
	if r.SeriesTicker != "" {
		fmt.Fprintf(&b, " in `%s`", r.SeriesTicker)
	}
	if r.Partial {
		b.WriteString("\n\nPartial search. More events exist beyond the scan limit. Narrow by series or use an exact ticker.")
	}
	if r.MatchesFound == 0 {
		b.WriteString("\n\nNo matches in these events. Try fewer keywords or a different series.")
	} else {
		b.WriteString("\n\n")
		b.WriteString(r.CandidateDetails())
	}
	if r.MatchesFound > 1 {
		b.WriteString("\n\nConfirm the exact ticker before using a candidate.")
	}
	return b.String()
}

// CandidateDetails preserves the outcome, event and timing for clients that
// read text only, without assuming the user wants to browse the search.
func (r SearchResult) CandidateDetails() string {
	var b strings.Builder
	for i, c := range r.Candidates {
		if i > 0 {
			b.WriteString("\n\n")
		}
		title := c.EventTitle
		if title == "" {
			title = c.Title
		}
		if c.EventSubtitle != "" {
			title += " · " + c.EventSubtitle
		}
		fmt.Fprintf(&b, "- **%s** · %s · %s", present.Text(c.Outcome), present.Text(title), present.Text(c.Status))
		if c.CloseTime != "" {
			fmt.Fprintf(&b, " · Scheduled close %s", c.CloseTime)
		}
		fmt.Fprintf(&b, "  \n  `%s` · Event `%s`", c.Ticker, c.EventTicker)
	}
	if r.MatchesFound > 0 && r.SeriesTicker == "KXNFLGAME" {
		b.WriteString("\n\nCheck the game date in the contract. Keyword matching does not verify kickoff.")
	}
	return b.String()
}

package mcpserver

import "github.com/prabogey/kalcp/internal/marketdata"

type searchInput struct {
	marketdata.SearchRequest
	Purpose string `json:"purpose,omitempty" jsonschema:"Use contract (default) to resolve one ticker, overview to cover a matchup, or browse for an explicit request to show search results."`
}

type searchOutput struct {
	marketdata.SearchResult
	Offline bool `json:"offline,omitempty"`
	purpose string
}

// A search cannot infer which outcomes the conversation already identifies.
// Give the assistant enough evidence to continue privately or ask one question.
func (s searchOutput) Markdown() string {
	if s.purpose == "browse" {
		return s.SearchResult.Markdown()
	}
	var guidance string
	switch {
	case s.Partial || s.MatchesFound > len(s.Candidates):
		guidance = "Partial results. Narrow by series or exact ticker before assuming a unique match. Ask only for missing detail."
	case len(s.Candidates) == 0:
		return "No matches in the searched events. Explain what could not be found and ask only for the missing detail."
	case len(s.Candidates) == 1:
		guidance = "If the date and outcome fit, use the ticker directly without a search recap."
	case s.purpose == "overview" && s.oneEvent():
		guidance = "One event. Get the requested result for each relevant outcome and show them together without a search recap."
	default:
		guidance = "Check the requested date and outcomes. If still ambiguous, offer only plausible choices with dates, outcomes and exact tickers. Wait for a choice, then use it without another search."
	}
	if len(s.Candidates) == 0 {
		return guidance
	}
	return guidance + "\n\n" + s.CandidateDetails()
}

func (s searchOutput) oneEvent() bool {
	for _, c := range s.Candidates {
		if c.EventTicker == "" || c.EventTicker != s.Candidates[0].EventTicker {
			return false
		}
	}
	return len(s.Candidates) > 0
}

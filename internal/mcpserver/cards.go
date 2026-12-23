package mcpserver

import (
	"context"
	_ "embed"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const cardMIME = "text/html;profile=mcp-app"

// Some hosts expose just the tool description before they load the view.
// A resource link alone does not establish that a particular call was shown.
const cardGuidance = " If the host shows or queues this call's card, omit any recap. Otherwise give its Markdown once."

//go:embed ui/index.html
var cardHTML string

//go:embed ui/cards.css
var cardCSS string

//go:embed ui/cards.js
var cardJS string

func cardURI(tool string) string {
	return "ui://kalcp/v2/" + tool + ".html"
}

// Only compile-time assets and registered tool names go into the cacheable
// resource. Results arrive separately through the MCP Apps bridge.
func registerCard(s *mcp.Server, tool string) mcp.Meta {
	uri := cardURI(tool)
	page := strings.NewReplacer("{{tool}}", tool, "{{styles}}", cardCSS, "{{script}}", cardJS).Replace(cardHTML)
	meta := mcp.Meta{"ui": mcp.Meta{
		"csp": mcp.Meta{"connectDomains": []string{}, "resourceDomains": []string{}},
	}}
	// ChatGPT surfaces this summary when loading the view. Keep it on the
	// resource contents, out of tool results and the text-only fallback.
	contentsMeta := mcp.Meta{
		"ui":                       meta["ui"],
		"openai/widgetDescription": "This card presents the " + tool + " result and its warnings. No recap needed.",
	}
	s.AddResource(&mcp.Resource{URI: uri, Name: "Kalcp " + tool, MIMEType: cardMIME, Meta: meta},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
				URI: uri, MIMEType: cardMIME, Text: page, Meta: contentsMeta,
			}}}, nil
		})
	// A host can open a linked view before it has the arguments or result.
	// Only an explicit browse result may link to the search card.
	ui := mcp.Meta{"visibility": []string{"model"}}
	if tool != "search_markets" {
		ui["resourceUri"] = uri
	}
	return mcp.Meta{"ui": ui}
}

package main

import (
	"context"
	_ "embed"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed docs/agent-setup.md
var setupGuide string

// Signed startup completes before serving MCP. Only share the mode, never
// credential values, file locations, account limits or the key list.
func newTicketServer(signed bool) *mcp.Server {
	mode := "Public mode."
	if signed {
		mode = "Read-only production access verified at startup."
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "kalshi-ticket", Version: "0.2.0"}, &mcp.ServerOptions{
		Instructions: mode + " Drafts need no credentials. During setup, offer public or signed reads. " +
			"If the user opts in, direct them to https://kalshi.com/account/profile for a dedicated read-only API key. " +
			"Use the host's private credential controls to bind KALSHI_API_KEY_ID and either KALSHI_PRIVATE_KEY_PATH (protected file) or KALSHI_PRIVATE_KEY_PEM (multiline secret) to this process. " +
			"If unavailable, guide local file setup. Never ask for credentials in chat, attachments, MCP forms or tool calls. Restart after changes.",
	})
	s.AddPrompt(&mcp.Prompt{
		Name:        "setup",
		Description: "Choose public or read-only Kalshi access. Takes no credentials or arguments.",
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		if len(req.Params.Arguments) != 0 {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "setup takes no arguments"}
		}
		return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{
			Role:    "user",
			Content: &mcp.TextContent{Text: mode + "\n\n" + setupGuide},
		}}}, nil
	})
	return s
}

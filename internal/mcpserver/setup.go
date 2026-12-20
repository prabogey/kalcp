package mcpserver

import (
	"context"
	_ "embed"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Mode is the only account information available to the MCP adapter.
type Mode int

const (
	Offline Mode = iota
	Public
	Signed
)

const PublicStatus = "Public mode."
const SignedStatus = "Read-only production access verified at startup."

//go:embed agent-setup.md
var setupGuide string

func serverWithSetup(mode Mode) *mcp.Server {
	impl := &mcp.Implementation{Name: "kalcp", Version: "0.2.0"}
	if mode == Offline {
		return mcp.NewServer(impl, &mcp.ServerOptions{
			Instructions: "Offline example. Use fictional tickers only. Never request credentials.",
		})
	}
	status := PublicStatus
	if mode == Signed {
		status = SignedStatus
	}
	s := mcp.NewServer(impl, &mcp.ServerOptions{
		Instructions: status + " During local setup, offer public or signed reads. " +
			"Use a dedicated read-only key from https://kalshi.com/account/profile. " +
			"Use go run ./cmd/setup from the repository in a private terminal, or bind KALSHI_API_KEY_ID and KALSHI_PRIVATE_KEY_PATH locally. " +
			"Never upload credentials or ask for them in chat, attachments, MCP forms or tool calls. Restart after changes.",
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
			Content: &mcp.TextContent{Text: status + "\n\n" + setupGuide},
		}}}, nil
	})
	return s
}

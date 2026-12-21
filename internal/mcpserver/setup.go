package mcpserver

import (
	"context"
	_ "embed"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/buildinfo"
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
	impl := &mcp.Implementation{Name: "kalcp", Version: buildinfo.ID()}
	if mode == Offline {
		return mcp.NewServer(impl, &mcp.ServerOptions{
			Instructions: "Offline example. Use fictional tickers only. Never request credentials.",
		})
	}
	status := PublicStatus
	if mode == Signed {
		status = SignedStatus
	}
	status += buildinfo.Description()
	s := mcp.NewServer(impl, &mcp.ServerOptions{
		Instructions: status + " Manage setup through chat using https://github.com/prabogey/kalcp/blob/main/AGENTS.md. " +
			"For optional signed reads, use --bundle --connect on the computer to open Kalcp's local setup tab and register its public key. " +
			"Never upload credentials or ask for them in messages, attachments, MCP forms or tool calls.",
	})
	s.AddPrompt(&mcp.Prompt{
		Name:        "setup",
		Description: "Choose public access or connect Kalshi in a local setup tab. Takes no credentials or arguments.",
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

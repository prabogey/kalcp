// Command offline runs the real MCP adapter with fictional markets only.
// It has no credential loader and makes no network requests.
package main

import (
	"context"
	"log"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prabogey/kalcp/internal/mcpserver"
	"github.com/prabogey/kalcp/internal/sample"
	"github.com/prabogey/kalcp/internal/ticket"
)

func main() {
	d := ticket.New(sample.Source{})
	s := mcpserver.New(mcpserver.Offline, func(ctx context.Context, req ticket.Request) string {
		lines := strings.Split(d.Draft(ctx, req), "\n")
		for i, line := range lines {
			if strings.HasPrefix(line, "https://kalshi.com/events/") {
				lines[i] = "Fictional event. No market link."
			}
		}
		return "OFFLINE EXAMPLE\n" + strings.Join(lines, "\n")
	})
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}

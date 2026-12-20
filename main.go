// Command kalcp runs a local, read-only MCP server over standard input and output.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/mcpserver"
	"github.com/prabogey/kalcp/internal/ticket"
)

func main() {
	check := flag.Bool("check-auth", false, "verify production credentials, print the read budget and exit")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	client, limits, err := kalshi.New(ctx, *check)
	if err != nil {
		log.Fatal(err)
	}
	if *check {
		fmt.Printf("Verified read-only access to Kalshi production. Tier %s, read refill %d tokens/s, capacity %d tokens.\n", limits.Tier, limits.Read.Rate, limits.Read.Capacity)
		return
	}
	mode := mcpserver.Public
	if client.Signed() {
		mode = mcpserver.Signed
	}
	server := mcpserver.New(mode, ticket.New(client).Draft)
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

// Command kalcp runs a local, read-only MCP server over standard input and output.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/mcpserver"
	"github.com/prabogey/kalcp/internal/ticket"
)

func main() {
	profile := flag.String("config", "", "use the read-only profile written by setup (absolute path)")
	check := flag.Bool("check-auth", false, "verify production credentials, print the read budget and exit")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "config" && *profile == "" {
			log.Fatal("--config requires a profile path")
		}
	})
	client, limits, err := kalshi.New(ctx, *profile, *check)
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
	if err := server.Run(ctx, mcpserver.Stdio()); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

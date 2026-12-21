// Command offline runs the real MCP adapter with fictional markets only.
// It has no credential loader and makes no network requests.
package main

import (
	"context"
	"log"

	"github.com/prabogey/kalcp/internal/mcpserver"
	"github.com/prabogey/kalcp/internal/sample"
)

func main() {
	s := mcpserver.New(mcpserver.Offline, sample.Source{})
	if err := s.Run(context.Background(), mcpserver.Stdio()); err != nil {
		log.Fatal(err)
	}
}

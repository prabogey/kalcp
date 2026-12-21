package mcpserver

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/sample"
	"github.com/prabogey/kalcp/internal/ticket"
)

func TestMalformedSetupRedaction(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	server, client := mcp.NewInMemoryTransports()
	session, err := New(Public, ticket.New(sample.Source{}).Draft).Connect(ctx, safeTransport{server}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	conn, err := client.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	send := func(body string) {
		t.Helper()
		msg, err := jsonrpc.DecodeMessage([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Write(ctx, msg); err != nil {
			t.Fatal(err)
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if _, err := conn.Read(ctx); err != nil {
		t.Fatal(err)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"prompts/get","params":{"name":"setup","arguments":["synthetic-secret"]}}`)
	msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	res, ok := msg.(*jsonrpc.Response)
	var wire *jsonrpc.Error
	if !ok || !errors.As(res.Error, &wire) || wire.Code != jsonrpc.CodeInvalidParams {
		t.Fatal("expected invalid parameters")
	}
	raw, err := jsonrpc.EncodeMessage(msg)
	if err != nil || strings.Contains(string(raw), "synthetic-secret") || !strings.Contains(string(raw), `"id":2`) {
		t.Fatal("request echoed or response id lost")
	}
}

package mcpserver

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Stdio keeps malformed setup parameters out of protocol errors. The SDK can
// include the raw request in a decode error before any prompt handler runs.
func Stdio() mcp.Transport { return safeTransport{&mcp.StdioTransport{}} }

type safeTransport struct{ mcp.Transport }
type safeConnection struct{ mcp.Connection }

func (t safeTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	conn, err := t.Transport.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return safeConnection{conn}, nil
}

func (c safeConnection) Write(ctx context.Context, msg jsonrpc.Message) error {
	if res, ok := msg.(*jsonrpc.Response); ok && res.Error != nil {
		var rpcErr *jsonrpc.Error
		if errors.As(res.Error, &rpcErr) && rpcErr.Code == jsonrpc.CodeInvalidParams {
			msg = &jsonrpc.Response{ID: res.ID, Error: &jsonrpc.Error{
				Code: rpcErr.Code, Message: "Invalid parameters. The setup prompt takes no arguments.",
			}}
		}
	}
	return c.Connection.Write(ctx, msg)
}

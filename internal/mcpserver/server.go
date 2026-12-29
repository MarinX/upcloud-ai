// Package mcpserver builds the upcloud-ai MCP server from the tool registry.
package mcpserver

import (
	"fmt"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marinx/upcloud-ai/internal/tools"
	"github.com/marinx/upcloud-ai/internal/upc"
)

// Options configures New.
type Options struct {
	// Version is sent as the MCP implementation version. "dev" if empty.
	Version string
	// Toolsets selects which tools are served. See tools.ParseToolsets.
	Toolsets []tools.Toolset
	// Logger receives the SDK's server activity. Nil means silent.
	Logger *slog.Logger
}

// New builds an MCP server with the tools of the selected toolsets. It
// returns an error if the selection contains no tools.
//
// The caller runs it with srv.Run(ctx, transport). On context cancellation
// Run returns ctx.Err(), which means a normal shutdown.
func New(api upc.API, reg *tools.Registry, opts Options) (*mcp.Server, error) {
	selected := reg.Select(opts.Toolsets)
	if len(selected) == 0 {
		return nil, fmt.Errorf("mcpserver: no tools in toolsets %q", opts.Toolsets)
	}

	version := opts.Version
	if version == "" {
		version = "dev"
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "upcloud-ai", Version: version}, &mcp.ServerOptions{
		// A non-nil, empty value turns off the SDK's legacy default
		// {"logging":{}}. The tools capability is still added when tools are.
		Capabilities: &mcp.ServerCapabilities{},
		Logger:       opts.Logger,
	})
	for _, e := range selected {
		e.AddToMCP(srv, api)
	}
	return srv, nil
}

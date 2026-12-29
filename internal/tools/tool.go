package tools

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marinx/upcloud-ai/internal/upc"
)

// Tool is one read-only tool, defined once and served by both the MCP and CLI
// front-ends.
//
// In must be a struct, because MCP needs an object input schema. Out is our
// own output type, never a raw SDK type. Field descriptions for both come from
// `jsonschema:"..."` struct tags.
type Tool[In, Out any] struct {
	Name        string
	Title       string
	Description string
	Toolset     Toolset
	Run         func(ctx context.Context, api upc.API, in In) (Out, error)
}

// Info is the type-free description of a tool.
type Info struct {
	Name        string
	Title       string
	Description string
	Toolset     Toolset
}

// Entry is a tool with its types erased, so tools of different types fit in
// one registry. Only *Tool implements it.
type Entry interface {
	Info() Info
	AddToMCP(s *mcp.Server, api upc.API)
	check() error
}

var _ Entry = (*Tool[struct{}, struct{}])(nil)

// Info implements Entry.
func (t *Tool[In, Out]) Info() Info {
	return Info{Name: t.Name, Title: t.Title, Description: t.Description, Toolset: t.Toolset}
}

// AddToMCP registers the tool on s with the SDK's typed AddTool, so the SDK
// infers the schemas, validates input and fills the structured output.
// Errors from Run are mapped by toolError before the SDK turns them into a
// tool error the model can read.
func (t *Tool[In, Out]) AddToMCP(s *mcp.Server, api upc.API) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        t.Name,
		Title:       t.Title,
		Description: t.Description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, Title: t.Title},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		out, err := t.Run(ctx, api, in)
		if err != nil {
			var zero Out
			return nil, zero, toolError(err)
		}
		return nil, out, nil
	})
}

var errNilTool = errors.New("nil tool")

func (t *Tool[In, Out]) check() error {
	if t == nil {
		return errNilTool
	}
	if t.Run == nil {
		return errors.New("run function is nil")
	}
	return nil
}

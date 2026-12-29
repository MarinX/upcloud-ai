package tools

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marinx/upcloud-ai/internal/upc"
)

// connect starts an MCP server with every built-in tool over in-memory
// transports and returns a connected client session. The server is connected
// first, then the client.
func connect(t *testing.T, api upc.API) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()

	srv := mcp.NewServer(&mcp.Implementation{Name: "upcloud-ai-test", Version: "test"}, nil)
	for _, e := range All() {
		e.AddToMCP(srv, api)
	}
	serverT, clientT := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })

	cl := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	cs, err := cl.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// asMap round-trips v through JSON so schemas can be inspected without
// depending on the concrete type the client decodes them into.
func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMCPListTools(t *testing.T) {
	cs := connect(t, &fakeAPI{})

	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != len(All()) {
		t.Fatalf("listed %d tools, want %d", len(res.Tools), len(All()))
	}
	for _, tl := range res.Tools {
		if tl.Annotations == nil || !tl.Annotations.ReadOnlyHint {
			t.Errorf("%s: readOnlyHint not set", tl.Name)
		}
		if tl.Title == "" || tl.Annotations == nil || tl.Annotations.Title != tl.Title {
			t.Errorf("%s: title %q / annotation title mismatch", tl.Name, tl.Title)
		}
		if tl.Description == "" {
			t.Errorf("%s: empty description", tl.Name)
		}
		if in := asMap(t, tl.InputSchema); in["type"] != "object" {
			t.Errorf("%s: input schema type = %v, want object", tl.Name, in["type"])
		}
		if tl.OutputSchema == nil {
			t.Errorf("%s: no output schema", tl.Name)
		}
	}
}

func TestMCPAccountOverviewSchema(t *testing.T) {
	cs := connect(t, &fakeAPI{})
	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var tl *mcp.Tool
	for _, x := range res.Tools {
		if x.Name == "account_overview" {
			tl = x
		}
	}
	if tl == nil {
		t.Fatal("account_overview not listed")
	}

	out := asMap(t, tl.OutputSchema)
	props, _ := out["properties"].(map[string]any)
	for _, k := range []string{"username", "account_type", "balance", "resource_limits"} {
		p, ok := props[k].(map[string]any)
		if !ok {
			t.Errorf("output schema has no property %q", k)
			continue
		}
		if d, _ := p["description"].(string); d == "" {
			t.Errorf("output property %q has no description", k)
		}
	}
	rl, _ := props["resource_limits"].(map[string]any)
	rlProps, _ := rl["properties"].(map[string]any)
	if len(rlProps) != 14 {
		t.Errorf("resource_limits has %d properties, want 14", len(rlProps))
	}
	if m, _ := rlProps["memory"].(map[string]any); !strings.Contains(m["description"].(string), "MiB") {
		t.Errorf("memory description %v should state the unit", m["description"])
	}
}

func TestMCPCallAccountOverview(t *testing.T) {
	api := &fakeAPI{
		account: testAccount(12345.67),
		details: &upcloud.AccountDetails{Currency: "EUR", Type: upcloud.AccountTypeMain, Email: "PII_EMAIL"},
	}
	cs := connect(t, api)

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "account_overview", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("IsError = true: %+v", res.Content)
	}

	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var got AccountOverview
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Username != "apiuser01" || got.AccountType != "main" || got.Balance != "123.46 EUR" || got.ResourceLimits.Cores != 64 {
		t.Errorf("structured content = %+v", got)
	}
	if len(res.Content) == 0 {
		t.Error("Content is empty; the SDK should fill it with the JSON output")
	}
	if strings.Contains(string(b), "PII_") {
		t.Errorf("structured content leaks PII: %s", b)
	}
}

func TestMCPCallMapsErrors(t *testing.T) {
	api := &fakeAPI{accountErr: &upcloud.Problem{Status: 401, Title: "Authentication failed"}}
	cs := connect(t, api)

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "account_overview", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("protocol error %v; want a tool error result", err)
	}
	if !res.IsError {
		t.Fatal("IsError = false, want true")
	}
	if len(res.Content) == 0 {
		t.Fatal("no content in error result")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is %T, want *mcp.TextContent", res.Content[0])
	}
	want := `UpCloud rejected the API token (HTTP 401). Check UPCLOUD_TOKEN or run "upctl account login --with-token".`
	if text.Text != want {
		t.Errorf("error text = %q\nwant       %q", text.Text, want)
	}
}

func TestMCPRejectsUnknownArguments(t *testing.T) {
	cs := connect(t, &fakeAPI{account: testAccount(1), details: &upcloud.AccountDetails{}})
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "account_overview", Arguments: map[string]any{"zone": "fi-hel1"}})
	if err == nil && !res.IsError {
		t.Fatal("unknown argument accepted; want the SDK's input validation to reject it")
	}
}

func TestAllRegistersCleanly(t *testing.T) {
	if _, err := NewRegistry(All()...); err != nil {
		t.Fatalf("NewRegistry(All()...): %v", err)
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "t", Version: "t"}, nil)
	for _, e := range All() {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: AddToMCP panicked: %v", e.Info().Name, r)
				}
			}()
			e.AddToMCP(srv, &fakeAPI{})
		}()
	}
}

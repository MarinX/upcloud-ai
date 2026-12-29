package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/request"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marinx/upcloud-ai/internal/tools"
	"github.com/marinx/upcloud-ai/internal/upc"
)

// fakeAPI implements the two upc.API methods account_overview needs. Any
// other method panics through the nil embedded interface.
type fakeAPI struct{ upc.API }

func (fakeAPI) GetAccount(context.Context) (*upcloud.Account, error) {
	return &upcloud.Account{Credits: 12345.67, UserName: "apiuser01", ResourceLimits: upcloud.ResourceLimits{Cores: 64}}, nil
}

func (fakeAPI) GetAccountDetails(context.Context, *request.GetAccountDetailsRequest) (*upcloud.AccountDetails, error) {
	return &upcloud.AccountDetails{Currency: "EUR", Type: upcloud.AccountTypeMain}, nil
}

func allTools(t *testing.T) *tools.Registry {
	t.Helper()
	reg, err := tools.NewRegistry(tools.All()...)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// connect runs srv over in-memory transports and returns a client session.
// The SDK client is modern by default: it starts with server/discover.
func connect(t *testing.T, srv *mcp.Server) *mcp.ClientSession {
	t.Helper()
	serverT, clientT := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(t.Context(), serverT, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil).Connect(t.Context(), clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestNewServerInfo(t *testing.T) {
	for _, tc := range []struct{ version, want string }{{"1.2.3", "1.2.3"}, {"", "dev"}} {
		srv, err := New(fakeAPI{}, allTools(t), Options{Version: tc.version, Toolsets: []tools.Toolset{tools.Core}})
		if err != nil {
			t.Fatal(err)
		}
		res := connect(t, srv).InitializeResult()

		if res.ProtocolVersion != "2026-07-28" {
			t.Errorf("protocol version = %q, want 2026-07-28 (modern path)", res.ProtocolVersion)
		}
		if res.ServerInfo == nil || res.ServerInfo.Name != "upcloud-ai" || res.ServerInfo.Version != tc.want {
			t.Errorf("server info = %+v, want upcloud-ai %s", res.ServerInfo, tc.want)
		}
		if res.Capabilities == nil || res.Capabilities.Tools == nil {
			t.Errorf("tools capability missing: %+v", res.Capabilities)
		}
		if caps, _ := json.Marshal(res.Capabilities); strings.Contains(string(caps), `"logging"`) {
			t.Errorf("legacy logging capability is advertised: %s", caps)
		}
	}
}

type empty struct{}

func testTool(name string, set tools.Toolset) *tools.Tool[empty, empty] {
	return &tools.Tool[empty, empty]{
		Name: name, Title: "T " + name, Description: "D " + name, Toolset: set,
		Run: func(context.Context, upc.API, empty) (empty, error) { return empty{}, nil },
	}
}

func testRegistry(t *testing.T) *tools.Registry {
	t.Helper()
	reg, err := tools.NewRegistry(testTool("core_one", tools.Core), testTool("cost_one", tools.Cost), testTool("core_two", tools.Core))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestNewSelectsToolsets(t *testing.T) {
	tests := []struct {
		sets []tools.Toolset
		want string
	}{
		{[]tools.Toolset{tools.Cost}, "cost_one"},
		{[]tools.Toolset{tools.Core}, "core_one,core_two"},
		{[]tools.Toolset{tools.Cost, tools.Core}, "core_one,core_two,cost_one"},
	}
	for _, tc := range tests {
		srv, err := New(fakeAPI{}, testRegistry(t), Options{Toolsets: tc.sets})
		if err != nil {
			t.Fatal(err)
		}
		res, err := connect(t, srv).ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tl := range res.Tools {
			names = append(names, tl.Name)
		}
		// The SDK lists tools sorted by name (go-sdk mcp/features.go).
		slices.Sort(names)
		if got := strings.Join(names, ","); got != tc.want {
			t.Errorf("toolsets %v: listed %v, want %s", tc.sets, names, tc.want)
		}
	}
}

func TestNewNoTools(t *testing.T) {
	for _, sets := range [][]tools.Toolset{{tools.Network}, nil} {
		srv, err := New(fakeAPI{}, testRegistry(t), Options{Toolsets: sets})
		if err == nil {
			t.Errorf("toolsets %v: want error", sets)
		}
		if srv != nil {
			t.Errorf("toolsets %v: got a server with the error", sets)
		}
		if len(sets) > 0 && !strings.Contains(err.Error(), `"network"`) {
			t.Errorf("error %q should name the toolset", err)
		}
	}
}

func TestCallAccountOverview(t *testing.T) {
	srv, err := New(fakeAPI{}, allTools(t), Options{Toolsets: []tools.Toolset{tools.Core}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := connect(t, srv).CallTool(t.Context(), &mcp.CallToolParams{Name: "account_overview", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("IsError: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"balance":"123.46 EUR"`) {
		t.Errorf("structured content = %s", b)
	}
}

// modernMeta is the per-request _meta of protocol 2026-07-28.
var modernMeta = map[string]any{
	"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
	"io.modelcontextprotocol/clientCapabilities": map[string]any{},
	"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "framing-test", "version": "test"},
}

// runStdio runs srv over pipes, writes the requests as newline-delimited
// JSON, and returns every output line until a response for each id arrives.
// It then closes the input and checks that Run ends without error.
func runStdio(t *testing.T, srv *mcp.Server, requests []map[string]any) []string {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	runErr := make(chan error, 1)
	go func() {
		runErr <- srv.Run(context.Background(), &mcp.IOTransport{Reader: inR, Writer: outW})
		_ = outW.Close()
	}()

	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(outR)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()

	pending := make(map[float64]bool)
	for _, req := range requests {
		b, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := inW.Write(append(b, '\n')); err != nil {
			t.Fatalf("write: %v", err)
		}
		pending[float64(req["id"].(int))] = true
	}

	var got []string
	timeout := time.After(10 * time.Second)
	for len(pending) > 0 {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("output closed with %d responses missing", len(pending))
			}
			got = append(got, line)
			var msg map[string]any
			if json.Unmarshal([]byte(line), &msg) == nil {
				if id, ok := msg["id"].(float64); ok {
					delete(pending, id)
				}
			}
		case <-timeout:
			t.Fatalf("timed out; %d responses missing; got %q", len(pending), got)
		}
	}

	_ = inW.Close()
	select {
	case err := <-runErr:
		if err != nil {
			t.Errorf("Run ended with %v, want nil after input closed", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not end after input closed")
	}
	return got
}

func modernRequests() []map[string]any {
	return []map[string]any{
		{"jsonrpc": "2.0", "id": 1, "method": "server/discover", "params": map[string]any{"_meta": modernMeta}},
		{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{"_meta": modernMeta}},
		{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{
			"name": "account_overview", "arguments": map[string]any{}, "_meta": modernMeta,
		}},
	}
}

func TestStdioFraming(t *testing.T) {
	srv, err := New(fakeAPI{}, allTools(t), Options{Version: "1.2.3", Toolsets: []tools.Toolset{tools.Core}})
	if err != nil {
		t.Fatal(err)
	}
	lines := runStdio(t, srv, modernRequests())

	results := make(map[float64]map[string]any)
	for _, line := range lines {
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("output line is not JSON: %q", line)
		}
		if msg["jsonrpc"] != "2.0" {
			t.Errorf("line without jsonrpc 2.0: %q", line)
		}
		id, ok := msg["id"].(float64)
		if !ok {
			continue // a notification
		}
		if msg["error"] != nil {
			t.Errorf("id %v: error response: %q", id, line)
			continue
		}
		res, _ := msg["result"].(map[string]any)
		if res["resultType"] != "complete" {
			t.Errorf("id %v: resultType = %v, want complete", id, res["resultType"])
		}
		results[id] = res
	}

	disc := results[1]
	versions, _ := disc["supportedVersions"].([]any)
	if !containsString(versions, "2026-07-28") {
		t.Errorf("supportedVersions = %v, want 2026-07-28 in it", versions)
	}
	caps, _ := disc["capabilities"].(map[string]any)
	if caps["tools"] == nil {
		t.Errorf("discover capabilities lack tools: %v", caps)
	}
	if _, ok := caps["logging"]; ok {
		t.Errorf("discover advertises legacy logging: %v", caps)
	}
	meta, _ := disc["_meta"].(map[string]any)
	info, _ := meta["io.modelcontextprotocol/serverInfo"].(map[string]any)
	if info["name"] != "upcloud-ai" || info["version"] != "1.2.3" {
		t.Errorf("serverInfo = %v, want upcloud-ai 1.2.3", info)
	}

	toolList, _ := results[2]["tools"].([]any)
	if len(toolList) != 1 {
		t.Errorf("tools/list returned %d tools, want 1", len(toolList))
	}
	if results[3]["isError"] == true {
		t.Errorf("tools/call returned an error result: %v", results[3])
	}
}

func containsString(xs []any, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func TestLoggerUsed(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	srv, err := New(fakeAPI{}, allTools(t), Options{Toolsets: []tools.Toolset{tools.Core}, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}

	lines := runStdio(t, srv, modernRequests())

	if buf.Len() == 0 {
		t.Fatal("logger received nothing")
	}
	for _, line := range lines {
		if !json.Valid([]byte(line)) {
			t.Errorf("non-JSON line in protocol output: %q", line)
		}
	}
}

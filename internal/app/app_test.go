package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/request"
	"github.com/zalando/go-keyring"

	"github.com/marinx/upcloud-ai/internal/upc"
)

const fakeToken = "ucat_APP_TEST_FAKE_TOKEN"

type noKeyring struct{}

func (noKeyring) Get(string, string) (string, error) { return "", keyring.ErrNotFound }

// fakeAPI serves account_overview. Other methods panic (nil embedded API).
type fakeAPI struct{ upc.API }

func (fakeAPI) GetAccount(context.Context) (*upcloud.Account, error) {
	return &upcloud.Account{Credits: 100, UserName: "apiuser01"}, nil
}

func (fakeAPI) GetAccountDetails(context.Context, *request.GetAccountDetailsRequest) (*upcloud.AccountDetails, error) {
	return &upcloud.AccountDetails{Currency: "EUR", Type: upcloud.AccountTypeMain}, nil
}

// testDeps records what newAPI was called with.
type testDeps struct {
	gotToken, gotVersion string
}

func (td *testDeps) deps() deps {
	return deps{
		keyring: noKeyring{},
		newAPI: func(token, v string) (upc.API, error) {
			td.gotToken, td.gotVersion = token, v
			return fakeAPI{}, nil
		},
	}
}

func runSync(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	td := &testDeps{}
	err = run(t.Context(), args, strings.NewReader(""), &out, &errOut, td.deps())
	return out.String(), errOut.String(), err
}

func TestVersion(t *testing.T) {
	out, errOut, err := runSync(t, "version")
	if err != nil {
		t.Fatal(err)
	}
	if want := "upcloud-ai " + currentVersion() + "\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want empty", errOut)
	}

	old := version
	version = "v9.9.9"
	t.Cleanup(func() { version = old })
	if out, _, _ := runSync(t, "version"); out != "upcloud-ai v9.9.9\n" {
		t.Errorf("with ldflags version: stdout = %q", out)
	}
}

func TestToolsetsSource(t *testing.T) {
	// Without a token, a valid toolset gets as far as the token error; an
	// invalid one fails earlier with a toolset error. That shows which value
	// was used without starting a server.
	t.Setenv("UPCLOUD_TOKEN", "")

	tests := []struct {
		name    string
		env     string
		args    []string
		wantErr string
	}{
		{"default all", "", []string{"mcp"}, "no UpCloud API token"},
		{"env used without flag", "envbad", []string{"mcp"}, `"envbad"`},
		{"flag beats env", "envbad", []string{"mcp", "--toolsets", "flagbad"}, `"flagbad"`},
		{"valid env", "core", []string{"mcp"}, "no UpCloud API token"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envToolsets, tc.env)
			_, _, err := runSync(t, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestMCPErrorsBeforeServing(t *testing.T) {
	t.Setenv(envToolsets, "")

	t.Run("unknown toolset", func(t *testing.T) {
		t.Setenv("UPCLOUD_TOKEN", fakeToken)
		out, _, err := runSync(t, "mcp", "--toolsets", "bogus")
		if err == nil || !strings.Contains(err.Error(), `unknown toolset "bogus"`) {
			t.Fatalf("err = %v", err)
		}
		if out != "" {
			t.Errorf("stdout = %q, want empty", out)
		}
	})

	t.Run("no token", func(t *testing.T) {
		t.Setenv("UPCLOUD_TOKEN", "")
		out, _, err := runSync(t, "mcp")
		if !errors.Is(err, upc.ErrNoToken) {
			t.Fatalf("err = %v, want upc.ErrNoToken", err)
		}
		if out != "" {
			t.Errorf("stdout = %q, want empty", out)
		}
	})
}

var modernMeta = map[string]any{
	"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
	"io.modelcontextprotocol/clientCapabilities": map[string]any{},
	"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "app-test", "version": "test"},
}

func rpc(id int, method string, params map[string]any) []byte {
	if params == nil {
		params = map[string]any{}
	}
	params["_meta"] = modernMeta
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	return append(b, '\n')
}

// session runs `mcp` over pipes and returns a function that sends one request
// and returns its response line, plus a function that waits for Run to end.
func session(ctx context.Context, t *testing.T, td *testDeps, stderr io.Writer) (call func([]byte) map[string]any, closeIn func(), wait func() error) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"mcp", "--toolsets", "core"}, inR, outW, stderr, td.deps())
		_ = outW.Close()
	}()

	sc := bufio.NewScanner(outR)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	call = func(req []byte) map[string]any {
		t.Helper()
		if _, err := inW.Write(req); err != nil {
			t.Fatalf("write: %v", err)
		}
		for sc.Scan() {
			var msg map[string]any
			if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
				t.Fatalf("stdout line is not JSON: %q", sc.Text())
			}
			if _, ok := msg["id"]; ok {
				return msg
			}
		}
		t.Fatalf("stdout ended: %v", sc.Err())
		return nil
	}
	closeIn = func() { _ = inW.Close() }
	wait = func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("Run did not return")
			return nil
		}
	}
	return call, closeIn, wait
}

func TestMCPServes(t *testing.T) {
	t.Setenv("UPCLOUD_TOKEN", fakeToken)
	var errOut syncBuffer
	td := &testDeps{}
	call, closeIn, wait := session(t.Context(), t, td, &errOut)

	disc := call(rpc(1, "server/discover", nil))
	if disc["error"] != nil {
		t.Fatalf("discover error: %v", disc)
	}
	res := call(rpc(2, "tools/call", map[string]any{"name": "account_overview", "arguments": map[string]any{}}))
	result, _ := res["result"].(map[string]any)
	if res["error"] != nil || result["isError"] == true {
		t.Fatalf("tools/call failed: %v", res)
	}
	b, _ := json.Marshal(result["structuredContent"])
	if !strings.Contains(string(b), `"balance":"1.00 EUR"`) {
		t.Errorf("structured content = %s", b)
	}

	closeIn()
	if err := wait(); err != nil {
		t.Fatalf("Run after stdin closed = %v, want nil", err)
	}

	if td.gotToken != fakeToken || td.gotVersion != currentVersion() {
		t.Errorf("newAPI got (%q, %q)", td.gotToken, td.gotVersion)
	}
	logs := errOut.String()
	if !strings.Contains(logs, "token_source=env:UPCLOUD_TOKEN") {
		t.Errorf("stderr lacks token source: %q", logs)
	}
	if strings.Contains(logs, fakeToken) {
		t.Errorf("stderr contains the token: %q", logs)
	}
}

func TestMCPCancel(t *testing.T) {
	t.Setenv("UPCLOUD_TOKEN", fakeToken)
	ctx, cancel := context.WithCancel(t.Context())
	call, _, wait := session(ctx, t, &testDeps{}, io.Discard)

	if res := call(rpc(1, "server/discover", nil)); res["error"] != nil {
		t.Fatalf("discover error: %v", res)
	}
	cancel()
	if err := wait(); err != nil {
		t.Fatalf("Run after cancel = %v, want nil", err)
	}
}

// syncBuffer is a bytes.Buffer safe for the logger goroutine and the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

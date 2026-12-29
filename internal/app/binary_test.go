package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/marinx/upcloud-ai/internal/upc"
)

// buildBinary builds cmd/upcloud-ai into a temp dir and returns its path.
func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "upcloud-ai")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "github.com/marinx/upcloud-ai/cmd/upcloud-ai")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// proc is a running `upcloud-ai mcp`.
type proc struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	lines  chan string
	stderr *syncBuffer
}

func start(t *testing.T, bin string, env []string) *proc {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, "mcp", "--toolsets", "core")
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p := &proc{cmd: cmd, stdin: stdin, lines: make(chan string, 64), stderr: &syncBuffer{}}
	cmd.Stderr = p.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			p.lines <- sc.Text()
		}
		close(p.lines)
	}()
	return p
}

// call sends one request and returns its response. Every stdout line seen on
// the way must be JSON-RPC 2.0.
func (p *proc) call(t *testing.T, req []byte) map[string]any {
	t.Helper()
	if _, err := p.stdin.Write(req); err != nil {
		t.Fatalf("write: %v", err)
	}
	timeout := time.After(10 * time.Second)
	for {
		select {
		case line, ok := <-p.lines:
			if !ok {
				t.Fatalf("stdout closed; stderr: %s", p.stderr.String())
			}
			var msg map[string]any
			if err := json.Unmarshal([]byte(line), &msg); err != nil || msg["jsonrpc"] != "2.0" {
				t.Fatalf("stdout line is not JSON-RPC 2.0: %q", line)
			}
			if _, ok := msg["id"]; ok {
				return msg
			}
		case <-timeout:
			t.Fatalf("no response; stderr: %s", p.stderr.String())
		}
	}
}

// wait waits for the process to exit and checks that stdout had nothing left
// that is not JSON-RPC.
func (p *proc) wait(t *testing.T) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()
	select {
	case err := <-done:
		var exitErr *exec.ExitError
		if err != nil && !errors.As(err, &exitErr) {
			t.Fatalf("wait: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("process did not exit")
	}
	for line := range p.lines {
		if !json.Valid([]byte(line)) {
			t.Errorf("trailing non-JSON stdout line: %q", line)
		}
	}
	return p.cmd.ProcessState.ExitCode()
}

// testEnv is a minimal environment: a fake token, and a temp HOME so nothing
// of the user's is read.
func testEnv(t *testing.T) []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"UPCLOUD_TOKEN=" + fakeToken,
	}
}

func TestBinary(t *testing.T) {
	bin := buildBinary(t)

	t.Run("stdin closed", func(t *testing.T) {
		p := start(t, bin, testEnv(t))
		disc := p.call(t, rpc(1, "server/discover", nil))
		if disc["error"] != nil {
			t.Fatalf("discover error: %v", disc)
		}
		list := p.call(t, rpc(2, "tools/list", nil))
		result, _ := list["result"].(map[string]any)
		if tl, _ := result["tools"].([]any); len(tl) != 1 {
			t.Errorf("tools/list: %v", list)
		}
		_ = p.stdin.Close()
		if code := p.wait(t); code != 0 {
			t.Fatalf("exit code %d; stderr: %s", code, p.stderr.String())
		}
		logs := p.stderr.String()
		if !strings.Contains(logs, "token_source=env:UPCLOUD_TOKEN") || strings.Contains(logs, fakeToken) {
			t.Errorf("stderr = %q", logs)
		}
	})

	t.Run("SIGTERM", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("no SIGTERM on Windows")
		}
		p := start(t, bin, testEnv(t))
		if res := p.call(t, rpc(1, "server/discover", nil)); res["error"] != nil {
			t.Fatalf("discover error: %v", res)
		}
		if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if code := p.wait(t); code != 0 {
			t.Fatalf("exit code %d; stderr: %s", code, p.stderr.String())
		}
	})

	t.Run("startup error goes to stderr only", func(t *testing.T) {
		cmd := exec.CommandContext(t.Context(), bin, "mcp", "--toolsets", "bogus")
		cmd.Env = testEnv(t)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		if cmd.ProcessState.ExitCode() != 1 {
			t.Fatalf("exit code %d (err %v), want 1", cmd.ProcessState.ExitCode(), err)
		}
		if out.Len() != 0 {
			t.Errorf("stdout = %q, want empty", out.String())
		}
		if !strings.HasPrefix(errOut.String(), "upcloud-ai: ") {
			t.Errorf("stderr = %q", errOut.String())
		}
	})
}

// TestLiveBinary runs the real binary against the real UpCloud API.
//
//	UPCLOUD_AI_LIVE=1 go test -run TestLive -v ./internal/app/
func TestLiveBinary(t *testing.T) {
	if os.Getenv("UPCLOUD_AI_LIVE") != "1" {
		t.Skip("set UPCLOUD_AI_LIVE=1 to run against the real UpCloud API")
	}
	if _, _, err := upc.ResolveToken(os.Getenv, upc.SystemKeyring{}); err != nil {
		t.Skipf("no token: %v", err)
	}
	p := start(t, buildBinary(t), os.Environ())
	res := p.call(t, rpc(1, "tools/call", map[string]any{"name": "account_overview", "arguments": map[string]any{}}))
	result, _ := res["result"].(map[string]any)
	if res["error"] != nil || result["isError"] == true {
		t.Fatalf("account_overview failed: %v", res["error"])
	}
	t.Log("account_overview: ok")
	_ = p.stdin.Close()
	if code := p.wait(t); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

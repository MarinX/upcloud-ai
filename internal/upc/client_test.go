package upc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/client"
)

func TestNewRejectsEmptyToken(t *testing.T) {
	for _, tok := range []string{"", "  \n\t"} {
		c, err := New(Options{Token: tok})
		if !errors.Is(err, ErrNoToken) {
			t.Errorf("token %q: err = %v, want ErrNoToken", tok, err)
		}
		if c != nil {
			t.Errorf("token %q: got a client, want nil", tok)
		}
	}
}

func TestNewSendsBearerAndUserAgent(t *testing.T) {
	var (
		mu                 sync.Mutex
		calls              int
		gotMethod, gotPath string
		gotHeader          http.Header
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		gotMethod, gotPath, gotHeader = r.Method, r.URL.Path, r.Header.Clone()
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("null"))
	}))
	t.Cleanup(srv.Close)

	c, err := New(Options{Token: " ucat_TEST\n", Version: "1.2.3", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetAccount(t.Context()); err != nil {
		t.Fatalf("GetAccount: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("server got %d requests, want 1", calls)
	}
	if a := gotHeader.Get("Authorization"); a != "Bearer ucat_TEST" {
		t.Errorf("Authorization = %q, want trimmed bearer token", a)
	}
	wantUA := "upcloud-ai/1.2.3 upcloud-go-api/" + client.Version
	if ua := gotHeader.Get("User-Agent"); ua != wantUA {
		t.Errorf("User-Agent = %q, want %q", ua, wantUA)
	}
	if gotMethod != http.MethodGet || gotPath != "/1.3/account" {
		t.Errorf("request = %s %s, want GET /1.3/account", gotMethod, gotPath)
	}
}

func TestNewDefaultVersion(t *testing.T) {
	c, err := newSDKClient(Options{Token: "ucat_TEST"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "upcloud-ai/dev upcloud-go-api/" + client.Version; c.UserAgent != want {
		t.Errorf("UserAgent = %q, want %q", c.UserAgent, want)
	}
}

func TestNewIgnoresDebugBaseURLEnv(t *testing.T) {
	t.Setenv(client.EnvDebugAPIBaseURL, "http://evil.invalid")
	inner := &recordingRT{}

	c, err := New(Options{Token: "ucat_TEST", Transport: inner})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetAccount(t.Context()); err != nil {
		t.Fatalf("GetAccount: %v", err)
	}

	if inner.calls != 1 {
		t.Fatalf("calls = %d, want 1", inner.calls)
	}
	if u := inner.last.URL; u.Scheme != "https" || u.Host != "api.upcloud.com" {
		t.Fatalf("request went to %s://%s, want https://api.upcloud.com", u.Scheme, u.Host)
	}
}

func TestNewImmuneToSkipVerifyEnv(t *testing.T) {
	t.Setenv(client.EnvDebugSkipCertificateVerify, "1")
	base := &http.Transport{}

	if _, err := New(Options{Token: "ucat_TEST", Transport: base}); err != nil {
		t.Fatal(err)
	}
	if base.TLSClientConfig != nil {
		t.Fatalf("TLSClientConfig = %+v, want untouched (nil)", base.TLSClientConfig)
	}
}

// blockingRT waits until the request context is done.
type blockingRT struct{}

func (blockingRT) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestNewTimeout(t *testing.T) {
	tests := []struct {
		name string
		opt  time.Duration
		want time.Duration
	}{
		{"explicit", 2 * time.Second, 2 * time.Second},
		{"zero uses default", 0, DefaultTimeout},
		{"negative uses default", -time.Second, DefaultTimeout},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c, err := New(Options{Token: "ucat_TEST", Transport: blockingRT{}, Timeout: tc.opt})
				if err != nil {
					t.Fatal(err)
				}

				start := time.Now()
				_, err = c.GetAccount(context.Background())
				elapsed := time.Since(start)

				var uerr *url.Error
				if !errors.As(err, &uerr) || !uerr.Timeout() {
					t.Fatalf("err = %v, want a timeout *url.Error", err)
				}
				if elapsed != tc.want {
					t.Errorf("elapsed = %v, want %v", elapsed, tc.want)
				}
			})
		})
	}
}

func TestDefaultTimeoutValue(t *testing.T) {
	if DefaultTimeout != 30*time.Second {
		t.Fatalf("DefaultTimeout = %v, want 30s (decided 2026-12-27)", DefaultTimeout)
	}
}

func TestAPIIsReadOnly(t *testing.T) {
	typ := reflect.TypeFor[API]()
	if typ.NumMethod() == 0 {
		t.Fatal("API has no methods")
	}
	for method := range typ.Methods() {
		if name := method.Name; !strings.HasPrefix(name, "Get") {
			t.Errorf("API method %s does not start with Get; only reads belong in API", name)
		}
	}
}

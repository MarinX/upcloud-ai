package upc

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// recordingRT counts calls and answers 200 with an empty JSON body.
type recordingRT struct {
	calls int
	last  *http.Request
}

func (r *recordingRT) RoundTrip(req *http.Request) (*http.Response, error) {
	r.calls++
	r.last = req
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader("null")),
		Request:    req,
	}, nil
}

// closeBody records whether Close was called.
type closeBody struct {
	io.Reader
	closed bool
}

func (b *closeBody) Close() error { b.closed = true; return nil }

func TestReadOnlyGuard(t *testing.T) {
	tests := []struct {
		method  string
		allowed bool
	}{
		{"", true}, // empty means GET in net/http
		{http.MethodGet, true},
		{http.MethodHead, true},
		{http.MethodPost, false},
		{http.MethodPut, false},
		{http.MethodPatch, false},
		{http.MethodDelete, false},
		{http.MethodOptions, false},
		{http.MethodConnect, false},
		{http.MethodTrace, false},
		{"get", false}, // case-sensitive, like net/http
		{"PURGE", false},
	}

	for _, tc := range tests {
		t.Run("method="+tc.method, func(t *testing.T) {
			inner := &recordingRT{}
			guard := readOnlyTransport{next: inner}
			body := &closeBody{Reader: strings.NewReader("{}")}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.upcloud.invalid/1.3/server", body)
			if err != nil {
				t.Fatal(err)
			}
			req.Method = tc.method // set directly: NewRequest rejects some of these

			resp, err := guard.RoundTrip(req)

			if tc.allowed {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				_ = resp.Body.Close()
				if inner.calls != 1 {
					t.Errorf("inner calls = %d, want 1", inner.calls)
				}
				return
			}
			if !errors.Is(err, ErrReadOnly) {
				t.Fatalf("err = %v, want ErrReadOnly", err)
			}
			if resp != nil {
				t.Errorf("resp = %v, want nil", resp)
			}
			if inner.calls != 0 {
				t.Errorf("inner calls = %d, want 0", inner.calls)
			}
			if !body.closed {
				t.Error("request body not closed on refusal")
			}
			if !strings.Contains(err.Error(), tc.method+" /1.3/server") {
				t.Errorf("err = %q, want method and path", err)
			}
		})
	}
}

func TestReadOnlyGuardNilBody(t *testing.T) {
	guard := readOnlyTransport{next: &recordingRT{}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, "https://api.upcloud.invalid/1.3/server/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := guard.RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
		t.Errorf("resp = %v, want nil", resp)
	}
	if !errors.Is(err, ErrReadOnly) {
		t.Fatalf("err = %v, want ErrReadOnly", err)
	}
}

// TestGuardErrorThroughSDK checks that a refused write is still detectable
// after the SDK and net/http wrap the error. API has no write methods, so the
// SDK client's Post is used directly.
func TestGuardErrorThroughSDK(t *testing.T) {
	inner := &recordingRT{}
	c, err := newSDKClient(Options{Token: "ucat_TEST", Transport: inner})
	if err != nil {
		t.Fatal(err)
	}

	for name, call := range map[string]func() error{
		"POST":   func() error { _, err := c.Post(t.Context(), "/server", []byte(`{}`)); return err },
		"PUT":    func() error { _, err := c.Put(t.Context(), "/server/x", []byte(`{}`)); return err },
		"PATCH":  func() error { _, err := c.Patch(t.Context(), "/server/x", []byte(`{}`)); return err },
		"DELETE": func() error { _, err := c.Delete(t.Context(), "/server/x"); return err },
	} {
		if err := call(); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: err = %v, want ErrReadOnly", name, err)
		}
	}
	if inner.calls != 0 {
		t.Fatalf("inner transport called %d times, want 0", inner.calls)
	}
}

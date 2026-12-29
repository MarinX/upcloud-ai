package tools

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/client"

	"github.com/marinx/upcloud-ai/internal/upc"
)

type timeoutErr struct{}

func (timeoutErr) Error() string { return "i/o timeout" }
func (timeoutErr) Timeout() bool { return true }

func TestToolError(t *testing.T) {
	problem := func(status int, title string) error {
		return fmt.Errorf("get account: %w", &upcloud.Problem{Status: status, Title: title})
	}

	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "read-only refusal through url.Error",
			err:  &url.Error{Op: "Post", URL: "https://api.upcloud.com/1.3/server", Err: fmt.Errorf("%w: POST /1.3/server", upc.ErrReadOnly)},
			want: "upcloud-ai is read-only and refused this request.",
		},
		{name: "401", err: problem(401, "Authentication failed"), want: `UpCloud rejected the API token (HTTP 401). Check UPCLOUD_TOKEN or run "upctl account login --with-token".`},
		{name: "403", err: problem(403, "Permission denied"), want: "The API token is not allowed to do this (HTTP 403): Permission denied"},
		{name: "403 no title", err: problem(403, ""), want: "The API token is not allowed to do this (HTTP 403)"},
		{name: "404", err: problem(404, "Server not found"), want: "Not found (HTTP 404): Server not found"},
		{name: "429", err: problem(429, "Too many"), want: "UpCloud rate limit reached (HTTP 429). Wait and try again."},
		{name: "500", err: problem(500, "boom"), want: "UpCloud API error (HTTP 500). Try again later."},
		{name: "503", err: problem(503, ""), want: "UpCloud API error (HTTP 503). Try again later."},
		{name: "409 other", err: problem(409, "Conflict"), want: "UpCloud API error (HTTP 409): Conflict"},
		{
			name: "client.Error with unparseable body (proxy 502)",
			err:  fmt.Errorf("received malformed client error (%w): %w", errors.New("invalid character '<'"), &client.Error{ErrorCode: 502, ResponseBody: []byte("<html>")}),
			want: "UpCloud API error (HTTP 502). Try again later.",
		},
		{
			name: "client.Error 404",
			err:  &client.Error{ErrorCode: 404},
			want: "Not found (HTTP 404)",
		},
		{name: "client timeout", err: &url.Error{Op: "Get", URL: "https://api.upcloud.com/1.3/account", Err: timeoutErr{}}, want: "UpCloud API did not answer in time."},
		{name: "deadline exceeded", err: fmt.Errorf("get account: %w", context.DeadlineExceeded), want: "UpCloud API did not answer in time."},
		{name: "canceled", err: fmt.Errorf("get account: %w", context.Canceled), want: "The request was cancelled."},
		{name: "other", err: errors.New("something odd"), want: "upcloud-ai: something odd"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := toolError(tc.err)
			if got.Error() != tc.want {
				t.Errorf("message = %q\nwant      %q", got.Error(), tc.want)
			}
			if !errors.Is(got, tc.err) {
				t.Error("errors.Is(mapped, original) = false; the original must stay reachable")
			}
		})
	}
}

func TestToolErrorKeepsTypes(t *testing.T) {
	err := toolError(fmt.Errorf("x: %w", &upcloud.Problem{Status: 404, Title: "nope"}))
	var prob *upcloud.Problem
	if !errors.As(err, &prob) || prob.Status != 404 {
		t.Fatalf("errors.As to *upcloud.Problem failed on %v", err)
	}
}

func TestToolErrorNil(t *testing.T) {
	if err := toolError(nil); err != nil {
		t.Fatalf("toolError(nil) = %v, want nil", err)
	}
}

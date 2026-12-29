package tools

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/client"

	"github.com/marinx/upcloud-ai/internal/upc"
)

// modelError carries a short message for the model and keeps the original
// error for errors.Is, errors.As and logs.
type modelError struct {
	msg string
	err error
}

func (e *modelError) Error() string { return e.msg }
func (e *modelError) Unwrap() error { return e.err }

// toolError maps any error from a tool to a message the model can act on.
// It is applied once, in AddToMCP.
func toolError(err error) error {
	if err == nil {
		return nil
	}
	return &modelError{msg: describe(err), err: err}
}

func describe(err error) string {
	var (
		prob *upcloud.Problem
		cerr *client.Error
		uerr *url.Error
	)
	switch {
	case errors.Is(err, upc.ErrReadOnly):
		return "upcloud-ai is read-only and refused this request."
	case errors.As(err, &prob):
		return describeStatus(prob.Status, prob.Title)
	case errors.As(err, &cerr):
		return describeStatus(cerr.ErrorCode, "")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &uerr) && uerr.Timeout():
		return "UpCloud API did not answer in time."
	case errors.Is(err, context.Canceled):
		return "The request was cancelled."
	default:
		return "upcloud-ai: " + err.Error()
	}
}

func describeStatus(status int, title string) string {
	suffix := ""
	if title != "" {
		suffix = ": " + title
	}
	switch {
	case status == http.StatusUnauthorized:
		return `UpCloud rejected the API token (HTTP 401). Check UPCLOUD_TOKEN or run "upctl account login --with-token".`
	case status == http.StatusForbidden:
		return "The API token is not allowed to do this (HTTP 403)" + suffix
	case status == http.StatusNotFound:
		return "Not found (HTTP 404)" + suffix
	case status == http.StatusTooManyRequests:
		return "UpCloud rate limit reached (HTTP 429). Wait and try again."
	case status >= 500:
		return fmt.Sprintf("UpCloud API error (HTTP %d). Try again later.", status)
	default:
		return fmt.Sprintf("UpCloud API error (HTTP %d)%s", status, suffix)
	}
}

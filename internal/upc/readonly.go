package upc

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrReadOnly is returned for any request whose method is not GET or HEAD.
var ErrReadOnly = errors.New("upc: read-only: HTTP method not allowed")

// readOnlyTransport refuses every request except GET and HEAD before it
// reaches next. It is the outermost transport of every client built by New.
type readOnlyTransport struct {
	next http.RoundTripper
}

// RoundTrip implements http.RoundTripper.
func (t readOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.Method {
	case "", http.MethodGet, http.MethodHead: // "" means GET in net/http
		return t.next.RoundTrip(req)
	}
	// A RoundTripper must close the request body, even on error.
	if req.Body != nil {
		_ = req.Body.Close()
	}
	return nil, fmt.Errorf("%w: %s %s", ErrReadOnly, req.Method, req.URL.Path)
}

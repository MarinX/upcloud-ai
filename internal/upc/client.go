package upc

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/client"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/request"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/service"
)

// DefaultTimeout is the budget for one whole API call when Options.Timeout
// is not set.
const DefaultTimeout = 30 * time.Second

// Options configures New.
type Options struct {
	// Token is the UpCloud API token. Required. See ResolveToken.
	Token string
	// Version is the upcloud-ai version for the User-Agent. "dev" if empty.
	Version string
	// Timeout is the budget for one whole API call. DefaultTimeout if zero
	// or negative.
	Timeout time.Duration
	// BaseURL overrides the API base URL. For tests only.
	BaseURL string
	// Transport is the base transport, always wrapped by the read-only
	// guard. For tests only. Defaults to client.NewDefaultHTTPTransport().
	Transport http.RoundTripper
}

// API is the read-only subset of the UpCloud SDK service that tools may use.
// It grows one tool at a time. Every method must be a read.
//
// Results are raw SDK types and may contain secrets (for example
// ServerDetails.RemoteAccessPassword) or personal data (AccountDetails).
// Callers must map them to their own output types and never pass them
// through.
type API interface {
	GetAccount(ctx context.Context) (*upcloud.Account, error)
	GetAccountDetails(ctx context.Context, r *request.GetAccountDetailsRequest) (*upcloud.AccountDetails, error)
	GetServers(ctx context.Context) (*upcloud.Servers, error)
	GetServerDetails(ctx context.Context, r *request.GetServerDetailsRequest) (*upcloud.ServerDetails, error)
	GetFirewallRules(ctx context.Context, r *request.GetFirewallRulesRequest) (*upcloud.FirewallRules, error)
	GetZones(ctx context.Context) (*upcloud.Zones, error)
	GetPlans(ctx context.Context) (*upcloud.Plans, error)
	GetPricesByZone(ctx context.Context) (*upcloud.PricesByZone, error)
}

var _ API = (*service.Service)(nil)

// Client is a read-only UpCloud API client. Only the methods of API are
// reachable, and the transport refuses every method except GET and HEAD.
type Client struct {
	API
}

// New builds a read-only client. It does no network I/O.
func New(opts Options) (*Client, error) {
	c, err := newSDKClient(opts)
	if err != nil {
		return nil, err
	}
	return &Client{API: service.New(c)}, nil
}

// newSDKClient builds the SDK client.
func newSDKClient(opts Options) (*client.Client, error) {
	token := strings.TrimSpace(opts.Token)
	if token == "" {
		return nil, fmt.Errorf("%w: Options.Token is empty", ErrNoToken)
	}

	base := opts.Transport
	if base == nil {
		base = client.NewDefaultHTTPTransport()
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = client.APIBaseURL
	}
	version := opts.Version
	if version == "" {
		version = "dev"
	}

	// Our own http.Client: the guard is always the outermost transport, so the
	// SDK never sees a bare *http.Transport (UPCLOUD_DEBUG_SKIP_CERTIFICATE_VERIFY
	// then has no effect), and Timeout is set here instead of through
	// client.WithTimeout, which depends on option order.
	hc := &http.Client{
		Transport: readOnlyTransport{next: base},
		Timeout:   timeout,
	}

	// WithBaseURL is always passed so that UPCLOUD_DEBUG_API_BASE_URL cannot
	// redirect the token. client.WithLogger is never used: it logs full
	// response bodies, which can contain secrets.
	c := client.New("", "",
		client.WithBearerAuth(token),
		client.WithBaseURL(baseURL),
		client.WithHTTPClient(hc),
	)
	c.UserAgent = "upcloud-ai/" + version + " " + c.UserAgent
	return c, nil
}

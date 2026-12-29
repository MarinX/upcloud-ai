package tools

import (
	"context"
	"fmt"
	"math"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/request"

	"github.com/marinx/upcloud-ai/internal/upc"
)

// AccountOverview is the output of account_overview.
type AccountOverview struct {
	Username       string         `json:"username" jsonschema:"The account's username."`
	AccountType    string         `json:"account_type" jsonschema:"main for a main account, sub for a subaccount."`
	Balance        string         `json:"balance" jsonschema:"Credit balance with currency, for example 123.46 EUR. Shown as Denied when the API reports a zero balance, the same as upctl."`
	ResourceLimits ResourceLimits `json:"resource_limits" jsonschema:"The most of each resource the account may use."`
}

// ResourceLimits holds the 14 limits that SDK v8.42.0 parses. Descriptions
// are the official texts from the API's OpenAPI schema (accountResourceLimits).
type ResourceLimits struct {
	Cores                 int `json:"cores" jsonschema:"The maximum number of CPU cores allowed."`
	Memory                int `json:"memory" jsonschema:"The maximum amount of memory (in MiB) allowed."`
	GPUs                  int `json:"gpus" jsonschema:"The maximum number of GPUs allowed."`
	StorageHDD            int `json:"storage_hdd" jsonschema:"The maximum amount of HDD storage (in GiB) allowed."`
	StorageSSD            int `json:"storage_ssd" jsonschema:"The maximum amount of SSD storage (in GiB) allowed."`
	StorageMaxIOPS        int `json:"storage_maxiops" jsonschema:"The maximum amount of MaxiOPS storage (in GiB) allowed."`
	Networks              int `json:"networks" jsonschema:"The maximum number of networks allowed."`
	NetworkPeerings       int `json:"network_peerings" jsonschema:"The maximum number of network peerings allowed."`
	PublicIPv4            int `json:"public_ipv4" jsonschema:"The maximum number of public IPv4 addresses allowed."`
	PublicIPv6            int `json:"public_ipv6" jsonschema:"The maximum number of public IPv6 addresses allowed."`
	DetachedFloatingIPs   int `json:"detached_floating_ips" jsonschema:"The maximum number of detached floating IPs allowed."`
	LoadBalancers         int `json:"load_balancers" jsonschema:"The maximum number of load balancers allowed."`
	ManagedObjectStorages int `json:"managed_object_storages" jsonschema:"The maximum number of managed object storage instances allowed."`
	NTPExcessGiB          int `json:"ntp_excess_gib" jsonschema:"The maximum amount of excess NTP data (in GiB) allowed."`
}

var accountOverviewTool = &Tool[struct{}, AccountOverview]{
	Name:  "account_overview",
	Title: "UpCloud account overview",
	Description: "Show the UpCloud account behind the API token: username, account type (main or sub), " +
		`credit balance and resource limits. Use it for questions like "who am I", ` +
		`"how much credit do I have" or "what are my quotas".`,
	Toolset: Core,
	Run:     accountOverview,
}

func accountOverview(ctx context.Context, api upc.API, _ struct{}) (AccountOverview, error) {
	acc, err := api.GetAccount(ctx)
	if err != nil {
		return AccountOverview{}, fmt.Errorf("get account: %w", err)
	}
	det, err := api.GetAccountDetails(ctx, &request.GetAccountDetailsRequest{Username: acc.UserName})
	if err != nil {
		return AccountOverview{}, fmt.Errorf("get account details: %w", err)
	}

	// Only Currency and Type are taken from AccountDetails. The rest is
	// personal data (name, address, email, phone, VAT number).
	return AccountOverview{
		Username:       acc.UserName,
		AccountType:    string(det.Type),
		Balance:        formatBalance(acc.Credits, det.Currency),
		ResourceLimits: limitsFrom(acc.ResourceLimits),
	}, nil
}

// formatBalance matches upctl's account show: credits are in cents, and a
// zero balance is shown as "Denied". The float is for display only.
func formatBalance(credits float64, currency string) string {
	if math.Abs(credits) < 0.001 {
		return "Denied"
	}
	return fmt.Sprintf("%.2f %s", credits/100, currency)
}

func limitsFrom(l upcloud.ResourceLimits) ResourceLimits {
	return ResourceLimits{
		Cores:                 l.Cores,
		Memory:                l.Memory,
		GPUs:                  l.GPUs,
		StorageHDD:            l.StorageHDD,
		StorageSSD:            l.StorageSSD,
		StorageMaxIOPS:        l.StorageMaxIOPS,
		Networks:              l.Networks,
		NetworkPeerings:       l.NetworkPeerings,
		PublicIPv4:            l.PublicIPv4,
		PublicIPv6:            l.PublicIPv6,
		DetachedFloatingIPs:   l.DetachedFloatingIps,
		LoadBalancers:         l.LoadBalancers,
		ManagedObjectStorages: l.ManagedObjectStorages,
		NTPExcessGiB:          l.NTPExcessGiB,
	}
}

package upc

import (
	"os"
	"testing"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/request"
)

// TestLiveAPI calls every API method once against the real UpCloud API.
// Read-only GETs only. Skipped unless UPCLOUD_AI_LIVE=1 and a token resolves.
// Logs only counts and the token source, never names, IPs or the token.
//
//	UPCLOUD_AI_LIVE=1 go test -run TestLiveAPI -v ./internal/upc/
func TestLiveAPI(t *testing.T) {
	if os.Getenv("UPCLOUD_AI_LIVE") != "1" {
		t.Skip("set UPCLOUD_AI_LIVE=1 to run against the real UpCloud API")
	}
	token, src, err := ResolveToken(os.Getenv, SystemKeyring{})
	if err != nil {
		t.Skipf("no token: %v", err)
	}
	t.Logf("token source: %s", src)

	c, err := New(Options{Token: token, Version: "live-test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	acc, err := c.GetAccount(ctx)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	t.Log("GetAccount: ok")

	if _, err := c.GetAccountDetails(ctx, &request.GetAccountDetailsRequest{Username: acc.UserName}); err != nil {
		t.Errorf("GetAccountDetails: %v", err)
	} else {
		t.Log("GetAccountDetails: ok")
	}

	if z, err := c.GetZones(ctx); err != nil {
		t.Errorf("GetZones: %v", err)
	} else {
		t.Logf("GetZones: %d zones", len(z.Zones))
	}

	if p, err := c.GetPlans(ctx); err != nil {
		t.Errorf("GetPlans: %v", err)
	} else {
		t.Logf("GetPlans: %d plans", len(p.Plans))
	}

	if p, err := c.GetPricesByZone(ctx); err != nil {
		t.Errorf("GetPricesByZone: %v", err)
	} else {
		t.Logf("GetPricesByZone: %d zones", len(*p))
	}

	servers, err := c.GetServers(ctx)
	if err != nil {
		t.Fatalf("GetServers: %v", err)
	}
	t.Logf("GetServers: %d servers", len(servers.Servers))
	if len(servers.Servers) == 0 {
		t.Log("no servers: GetServerDetails and GetFirewallRules not exercised")
		return
	}

	uuid := servers.Servers[0].UUID
	if d, err := c.GetServerDetails(ctx, &request.GetServerDetailsRequest{UUID: uuid}); err != nil {
		t.Errorf("GetServerDetails: %v", err)
	} else {
		t.Logf("GetServerDetails: ok, %d storage devices", len(d.StorageDevices))
	}

	if fw, err := c.GetFirewallRules(ctx, &request.GetFirewallRulesRequest{ServerUUID: uuid}); err != nil {
		t.Errorf("GetFirewallRules: %v", err)
	} else {
		t.Logf("GetFirewallRules: %d rules", len(fw.FirewallRules))
	}
}

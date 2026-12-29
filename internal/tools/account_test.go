package tools

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
)

func testAccount(credits float64) *upcloud.Account {
	return &upcloud.Account{
		Credits:  credits,
		UserName: "apiuser01",
		ResourceLimits: upcloud.ResourceLimits{
			Cores: 64, DetachedFloatingIps: 50, ManagedObjectStorages: 50, Memory: 524288,
			NetworkPeerings: 20, Networks: 100, NTPExcessGiB: 20000, PublicIPv4: 100,
			PublicIPv6: 100, StorageHDD: 10240, StorageMaxIOPS: 10240, StorageSSD: 20480,
			LoadBalancers: 20, GPUs: 8,
		},
	}
}

func TestAccountOverview(t *testing.T) {
	tests := []struct {
		name        string
		credits     float64
		currency    string
		typ         upcloud.AccountType
		wantBalance string
	}{
		{"fractional cents", 12345.67, "EUR", upcloud.AccountTypeMain, "123.46 EUR"},
		{"zero is Denied", 0, "EUR", upcloud.AccountTypeMain, "Denied"},
		{"near zero is Denied", 0.0005, "EUR", upcloud.AccountTypeMain, "Denied"},
		{"negative near zero is Denied", -0.0005, "EUR", upcloud.AccountTypeMain, "Denied"},
		{"just above threshold", 0.002, "USD", upcloud.AccountTypeSubaccount, "0.00 USD"},
		{"negative balance", -500, "EUR", upcloud.AccountTypeMain, "-5.00 EUR"},
		{"other currency", 100, "USD", upcloud.AccountTypeSubaccount, "1.00 USD"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api := &fakeAPI{
				account: testAccount(tc.credits),
				details: &upcloud.AccountDetails{Currency: tc.currency, Type: tc.typ},
			}

			got, err := accountOverview(t.Context(), api, struct{}{})
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if api.gotDetailsUser != "apiuser01" {
				t.Errorf("details asked for %q, want the account's username", api.gotDetailsUser)
			}
			want := AccountOverview{
				Username:    "apiuser01",
				AccountType: string(tc.typ),
				Balance:     tc.wantBalance,
				ResourceLimits: ResourceLimits{
					Cores: 64, Memory: 524288, GPUs: 8, StorageHDD: 10240, StorageSSD: 20480,
					StorageMaxIOPS: 10240, Networks: 100, NetworkPeerings: 20, PublicIPv4: 100,
					PublicIPv6: 100, DetachedFloatingIPs: 50, LoadBalancers: 20,
					ManagedObjectStorages: 50, NTPExcessGiB: 20000,
				},
			}
			if got != want {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestAccountOverviewErrors(t *testing.T) {
	errAcc := errors.New("account boom")
	errDet := errors.New("details boom")

	_, err := accountOverview(t.Context(), &fakeAPI{accountErr: errAcc}, struct{}{})
	if !errors.Is(err, errAcc) || !strings.Contains(err.Error(), "get account:") {
		t.Errorf("account error: got %v", err)
	}

	_, err = accountOverview(t.Context(), &fakeAPI{account: testAccount(1), detailsErr: errDet}, struct{}{})
	if !errors.Is(err, errDet) || !strings.Contains(err.Error(), "get account details:") {
		t.Errorf("details error: got %v", err)
	}
}

// TestAccountOverviewNoPII fills every personal field of AccountDetails with a
// marker and checks that none reaches the output.
func TestAccountOverviewNoPII(t *testing.T) {
	det := &upcloud.AccountDetails{
		MainAccount: "PII_MAIN_ACCOUNT",
		Type:        upcloud.AccountTypeMain,
		Username:    "PII_DETAILS_USERNAME",
		FirstName:   "PII_FIRST",
		LastName:    "PII_LAST",
		Company:     "PII_COMPANY",
		Address:     "PII_ADDRESS",
		PostalCode:  "PII_POSTAL",
		City:        "PII_CITY",
		Email:       "PII_EMAIL@example.invalid",
		Phone:       "PII_PHONE",
		State:       "PII_STATE",
		Country:     "PII_COUNTRY",
		Currency:    "EUR",
		Language:    "PII_LANGUAGE",
		VATNnumber:  "PII_VAT",
		Timezone:    "PII_TIMEZONE",
	}
	got, err := accountOverview(t.Context(), &fakeAPI{account: testAccount(100), details: det}, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "PII_") {
		t.Fatalf("output contains personal data: %s", b)
	}
}

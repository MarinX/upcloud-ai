package tools

import (
	"context"

	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud"
	"github.com/UpCloudLtd/upcloud-go-api/v8/upcloud/request"

	"github.com/marinx/upcloud-ai/internal/upc"
)

// fakeAPI implements upc.API for tests. It embeds a nil upc.API, so a call to
// any method a test did not set up panics instead of silently passing.
type fakeAPI struct {
	upc.API

	account    *upcloud.Account
	accountErr error

	details    *upcloud.AccountDetails
	detailsErr error

	gotDetailsUser string
}

func (f *fakeAPI) GetAccount(context.Context) (*upcloud.Account, error) {
	return f.account, f.accountErr
}

func (f *fakeAPI) GetAccountDetails(_ context.Context, r *request.GetAccountDetailsRequest) (*upcloud.AccountDetails, error) {
	f.gotDetailsUser = r.Username
	return f.details, f.detailsErr
}

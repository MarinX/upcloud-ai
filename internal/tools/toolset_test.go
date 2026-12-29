package tools

import (
	"slices"
	"strings"
	"testing"
)

func TestParseToolsets(t *testing.T) {
	tests := []struct {
		in      string
		want    []Toolset
		wantErr string // substring of the error; empty means no error
	}{
		{in: "all", want: allToolsets},
		{in: " all ", want: allToolsets},
		{in: "all,", want: allToolsets},
		{in: "core", want: []Toolset{Core}},
		{in: "core,cost", want: []Toolset{Core, Cost}},
		{in: " cost , core ", want: []Toolset{Cost, Core}},
		{in: "core,core,cost,core", want: []Toolset{Core, Cost}},
		{in: "security,services,network,compute", want: []Toolset{Security, Services, Network, Compute}},
		{in: "", wantErr: "no toolsets given"},
		{in: " , ,", wantErr: "no toolsets given"},
		{in: "core,bogus", wantErr: `unknown toolset "bogus"`},
		{in: "Core", wantErr: `unknown toolset "Core"`},
		{in: "bogus,nope", wantErr: `"bogus", "nope"`},
		{in: "all,core", wantErr: `"all" cannot be combined`},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseToolsets(tc.in)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
				}
				if got != nil {
					t.Errorf("got %v with error, want nil", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseToolsetsUnknownListsValidNames(t *testing.T) {
	_, err := ParseToolsets("bogus")
	if err == nil || !strings.Contains(err.Error(), "valid: all, core, compute, network, services, cost, security") {
		t.Fatalf("err = %v, want the list of valid names", err)
	}
}

func TestParseToolsetsAllIsACopy(t *testing.T) {
	got, err := ParseToolsets("all")
	if err != nil {
		t.Fatal(err)
	}
	got[0] = "mutated"
	if allToolsets[0] != Core {
		t.Fatal("ParseToolsets(\"all\") returned the package slice, not a copy")
	}
}

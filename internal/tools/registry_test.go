package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/marinx/upcloud-ai/internal/upc"
)

type empty struct{}

func okRun(context.Context, upc.API, empty) (empty, error) { return empty{}, nil }

func tool(name string, set Toolset) *Tool[empty, empty] {
	return &Tool[empty, empty]{Name: name, Title: "T " + name, Description: "D " + name, Toolset: set, Run: okRun}
}

func TestNewRegistry(t *testing.T) {
	var nilTool *Tool[empty, empty]

	tests := []struct {
		name     string
		entries  []Entry
		wantErrs []string // all must appear; empty means success
	}{
		{name: "valid", entries: []Entry{tool("a_tool", Core), tool("b2", Cost)}},
		{name: "no entries", entries: nil},
		{name: "bad name uppercase", entries: []Entry{tool("Bad", Core)}, wantErrs: []string{`tool "Bad": name must match`}},
		{name: "bad name dash", entries: []Entry{tool("bad-name", Core)}, wantErrs: []string{`"bad-name": name must match`}},
		{name: "bad name leading digit", entries: []Entry{tool("1tool", Core)}, wantErrs: []string{`"1tool": name must match`}},
		{name: "empty name", entries: []Entry{tool("", Core)}, wantErrs: []string{`tool "": name must match`}},
		{name: "name too long", entries: []Entry{tool("a"+strings.Repeat("b", 64), Core)}, wantErrs: []string{"name must match"}},
		{name: "name max length ok", entries: []Entry{tool("a"+strings.Repeat("b", 63), Core)}},
		{
			name:     "empty title",
			entries:  []Entry{&Tool[empty, empty]{Name: "x", Description: "d", Toolset: Core, Run: okRun}},
			wantErrs: []string{`"x": title is empty`},
		},
		{
			name:     "empty description",
			entries:  []Entry{&Tool[empty, empty]{Name: "x", Title: "t", Toolset: Core, Run: okRun}},
			wantErrs: []string{`"x": description is empty`},
		},
		{name: "unknown toolset", entries: []Entry{tool("x", "bogus")}, wantErrs: []string{`unknown toolset "bogus"`}},
		{
			name:     "nil Run",
			entries:  []Entry{&Tool[empty, empty]{Name: "x", Title: "t", Description: "d", Toolset: Core}},
			wantErrs: []string{"entry 0: run function is nil"},
		},
		{name: "nil interface", entries: []Entry{nil}, wantErrs: []string{"entry 0: nil tool"}},
		{name: "nil *Tool", entries: []Entry{nilTool}, wantErrs: []string{"entry 0: nil tool"}},
		{name: "duplicate", entries: []Entry{tool("x", Core), tool("x", Cost)}, wantErrs: []string{`"x": duplicate name`}},
		{
			name:     "several violations reported together",
			entries:  []Entry{tool("Bad", "bogus"), tool("ok", Core), tool("ok", Core)},
			wantErrs: []string{`"Bad": name must match`, `"Bad": unknown toolset "bogus"`, `"ok": duplicate name`},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewRegistry(tc.entries...)
			if len(tc.wantErrs) == 0 {
				if err != nil {
					t.Fatalf("unexpected err: %v", err)
				}
				if r == nil {
					t.Fatal("nil registry without error")
				}
				return
			}
			if err == nil {
				t.Fatal("want error")
			}
			if r != nil {
				t.Error("got a registry with an error, want nil")
			}
			for _, want := range tc.wantErrs {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err = %q, want it to contain %q", err, want)
				}
			}
		})
	}
}

func TestSelect(t *testing.T) {
	r, err := NewRegistry(tool("c1", Core), tool("k1", Cost), tool("c2", Core), tool("s1", Security))
	if err != nil {
		t.Fatal(err)
	}
	names := func(es []Entry) string {
		var n []string
		for _, e := range es {
			n = append(n, e.Info().Name)
		}
		return strings.Join(n, ",")
	}

	tests := []struct {
		sets []Toolset
		want string
	}{
		{[]Toolset{Core}, "c1,c2"},
		{[]Toolset{Cost, Core}, "c1,k1,c2"}, // registration order, not toolset order
		{allToolsets, "c1,k1,c2,s1"},
		{[]Toolset{Network}, ""},
		{nil, ""},
	}
	for _, tc := range tests {
		if got := names(r.Select(tc.sets)); got != tc.want {
			t.Errorf("Select(%v) = %q, want %q", tc.sets, got, tc.want)
		}
	}
}

func TestRegistryKeepsOwnCopy(t *testing.T) {
	entries := []Entry{tool("a", Core)}
	r, err := NewRegistry(entries...)
	if err != nil {
		t.Fatal(err)
	}
	entries[0] = tool("b", Core)
	if got := r.Select([]Toolset{Core})[0].Info().Name; got != "a" {
		t.Fatalf("registry changed with caller's slice: got %q", got)
	}
}

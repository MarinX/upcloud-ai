package tools

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Toolset is a named group of tools that can be enabled together.
type Toolset string

// The toolsets. Small local models do best with only core and cost enabled.
const (
	Core     Toolset = "core"
	Compute  Toolset = "compute"
	Network  Toolset = "network"
	Services Toolset = "services"
	Cost     Toolset = "cost"
	Security Toolset = "security"
)

// allToolsets lists every toolset in display order.
var allToolsets = []Toolset{Core, Compute, Network, Services, Cost, Security}

func (t Toolset) valid() bool { return slices.Contains(allToolsets, t) }

// ParseToolsets parses a --toolsets value: "all" or a comma-separated list
// such as "core,cost". Names are trimmed, duplicates are removed, and order
// is kept.
func ParseToolsets(s string) ([]Toolset, error) {
	var (
		out     []Toolset
		sawAll  bool
		unknown []string
	)
	for part := range strings.SplitSeq(s, ",") {
		name := Toolset(strings.TrimSpace(part))
		switch {
		case name == "":
			continue
		case name == "all":
			sawAll = true
		case !name.valid():
			unknown = append(unknown, string(name))
		case !slices.Contains(out, name):
			out = append(out, name)
		}
	}

	switch {
	case len(unknown) > 0:
		return nil, fmt.Errorf("tools: unknown toolset %s (valid: all, %s)", quoteJoin(unknown), validNames())
	case sawAll && len(out) > 0:
		return nil, errors.New(`tools: "all" cannot be combined with other toolsets`)
	case sawAll:
		return slices.Clone(allToolsets), nil
	case len(out) == 0:
		return nil, fmt.Errorf(`tools: no toolsets given (use "all" or a comma-separated list of: %s)`, validNames())
	}
	return out, nil
}

func validNames() string {
	names := make([]string, len(allToolsets))
	for i, t := range allToolsets {
		names[i] = string(t)
	}
	return strings.Join(names, ", ")
}

func quoteJoin(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	return strings.Join(q, ", ")
}

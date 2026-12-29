package tools

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Registry is a validated, ordered set of tools.
type Registry struct {
	entries []Entry
}

// NewRegistry validates the entries and keeps their order. All violations are
// returned together, each naming the tool.
func NewRegistry(entries ...Entry) (*Registry, error) {
	var (
		errs []error
		seen = make(map[string]bool, len(entries))
	)
	for i, e := range entries {
		if e == nil {
			errs = append(errs, fmt.Errorf("tools: entry %d: %w", i, errNilTool))
			continue
		}
		if err := e.check(); err != nil {
			errs = append(errs, fmt.Errorf("tools: entry %d: %w", i, err))
			if errors.Is(err, errNilTool) {
				continue // Info would panic on a nil *Tool
			}
		}

		info := e.Info()
		bad := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("tools: tool %q: "+format, append([]any{info.Name}, args...)...))
		}
		if !namePattern.MatchString(info.Name) {
			bad("name must match %s", namePattern)
		}
		if info.Title == "" {
			bad("title is empty")
		}
		if info.Description == "" {
			bad("description is empty")
		}
		if !info.Toolset.valid() {
			bad("unknown toolset %q", info.Toolset)
		}
		if seen[info.Name] {
			bad("duplicate name")
		}
		seen[info.Name] = true
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return &Registry{entries: slices.Clone(entries)}, nil
}

// Select returns the entries in the given toolsets, in registration order.
func (r *Registry) Select(sets []Toolset) []Entry {
	var out []Entry
	for _, e := range r.entries {
		if slices.Contains(sets, e.Info().Toolset) {
			out = append(out, e)
		}
	}
	return out
}

// All returns every built-in tool.
func All() []Entry {
	return []Entry{
		accountOverviewTool,
	}
}

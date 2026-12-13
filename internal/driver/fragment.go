package driver

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/check"
)

// FragmentArgs collects kotlinc's flags of a multiplatform module's
// fragments: -Xfragments, -Xfragment-sources, -Xfragment-refines and the
// older -Xcommon-sources.
type FragmentArgs struct {
	names   []string
	sources map[string][]string
	refines map[string][]string
	common  []string
}

// Names takes -Xfragments=a,b.
func (a *FragmentArgs) Names(v string) error {
	for _, n := range strings.Split(v, ",") {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(a.names, n) {
			a.names = append(a.names, n)
		}
	}
	return nil
}

// Sources takes -Xfragment-sources=a:path,b:path.
func (a *FragmentArgs) Sources(v string) error {
	if a.sources == nil {
		a.sources = map[string][]string{}
	}
	for _, s := range strings.Split(v, ",") {
		name, path, ok := strings.Cut(s, ":")
		if !ok || name == "" || path == "" {
			return fmt.Errorf("incorrect fragment source %q: fragment:path", s)
		}
		a.sources[name] = append(a.sources[name], path)
	}
	return nil
}

// Refines takes -Xfragment-refines=b:a, b refines a.
func (a *FragmentArgs) Refines(v string) error {
	if a.refines == nil {
		a.refines = map[string][]string{}
	}
	for _, s := range strings.Split(v, ",") {
		from, to, ok := strings.Cut(s, ":")
		if !ok || from == "" || to == "" {
			return fmt.Errorf("incorrect fragment refinement %q: fragment:refined", s)
		}
		a.refines[from] = append(a.refines[from], to)
	}
	return nil
}

// Common takes -Xcommon-sources=path,path.
func (a *FragmentArgs) Common(v string) error {
	for _, p := range strings.Split(v, ",") {
		if p != "" {
			a.common = append(a.common, p)
		}
	}
	return nil
}

// Fragments returns the fragments the flags describe, nil if none.
// -Xcommon-sources without -Xfragments makes two: common, of those files,
// and the platform's, of the others, which refines it.
func (a *FragmentArgs) Fragments() ([]check.Fragment, error) {
	if len(a.names) == 0 {
		if len(a.sources) > 0 || len(a.refines) > 0 {
			return nil, fmt.Errorf("-Xfragment-sources and -Xfragment-refines need -Xfragments")
		}
		if len(a.common) == 0 {
			return nil, nil
		}
		return []check.Fragment{{Name: "common", Paths: cleanPaths(a.common)}, {Name: "platform", Refines: []string{"common"}, Rest: true}}, nil
	}
	var fs []check.Fragment
	for _, n := range a.names {
		fs = append(fs, check.Fragment{Name: n, Paths: cleanPaths(a.sources[n]), Refines: a.refines[n]})
	}
	for n := range a.sources {
		if !slices.Contains(a.names, n) {
			return nil, fmt.Errorf("-Xfragment-sources names fragment %s, which -Xfragments doesn't", n)
		}
	}
	for n, rs := range a.refines {
		for _, r := range append([]string{n}, rs...) {
			if !slices.Contains(a.names, r) {
				return nil, fmt.Errorf("-Xfragment-refines names fragment %s, which -Xfragments doesn't", r)
			}
		}
	}
	return fs, nil
}

func cleanPaths(ps []string) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = filepath.Clean(p)
	}
	return out
}

//go:build psistats

package psi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEngineStats prints the engine's counts for an eager parse of the
// repository's testdata.
func TestEngineStats(t *testing.T) {
	stats.reset()
	var p Parser
	err := filepath.WalkDir("../testdata", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".kt") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		p.parse(path, string(data), true)
		stats.tokens += len(p.kinds)
		if n := float64(len(p.kinds)); n > 1000 {
			stats.maxMarkers = max(stats.maxMarkers, float64(len(p.top.markers))/n)
			stats.maxProds = max(stats.maxProds, float64(len(p.top.prods))/n)
		}
		stats.sumMarkers += float64(len(p.top.markers))
		stats.sumProds += float64(len(p.top.prods))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	stats.print(os.Stdout)
}

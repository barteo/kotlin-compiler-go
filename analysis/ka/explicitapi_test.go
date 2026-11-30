package ka

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExplicitAPIMode checks that a session checks its sources in its
// Config.ExplicitAPIMode, as kotlinc's -Xexplicit-api: a public function
// that doesn't say its visibility or its return type is an error in strict
// mode only, and an internal one never is.
func TestExplicitAPIMode(t *testing.T) {
	cfg := withStdlib(t)
	src := filepath.Join(t.TempDir(), "a.kt")
	if err := os.WriteFile(src, []byte("fun foo() = Unit\n\ninternal fun bar() = Unit\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	const apiErr = "must be specified in explicit API mode"
	for _, tc := range []struct {
		mode    string
		wantErr bool
	}{
		{"", false},
		{"disable", false},
		{"strict", true},
	} {
		for _, open := range []func(Config) *Session{Open, OpenFacts} {
			c := cfg
			c.ExplicitAPIMode = tc.mode
			s := open(c)
			m, err := s.Update(context.Background(), []Source{{Path: src}})
			if err != nil {
				s.Close()
				t.Fatalf("mode %q: %v", tc.mode, err)
			}
			var got int
			for _, d := range m.Diagnostics {
				if strings.Contains(d.Message, apiErr) && d.Line == 1 {
					got++
				} else {
					t.Errorf("mode %q: unexpected diagnostic %+v", tc.mode, d)
				}
			}
			if (got > 0) != tc.wantErr {
				t.Errorf("mode %q (facts=%v): %d explicit API errors, want any: %v", tc.mode, s.facts, got, tc.wantErr)
			}
			m.Close()
			s.Close()
		}
	}

	s := Open(Config{ExplicitAPIMode: "loose"})
	defer s.Close()
	if _, err := s.Update(context.Background(), []Source{{Path: src}}); err == nil || !strings.Contains(err.Error(), "invalid explicit API mode") {
		t.Errorf("mode loose: error %v, want an invalid explicit API mode", err)
	}
}

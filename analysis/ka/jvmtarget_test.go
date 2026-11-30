package ka

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/driver"
)

// TestJVMTarget checks that a session checks its sources for its
// Config.JVMTarget: a call of an inline function from a library built for
// JVM 11 is an error for 1.8 and isn't for 11, as kotlinc's
// INLINE_FROM_HIGHER_PLATFORM. Without a target, it isn't either, as in
// an Analysis API session, which has no FirJvmTargetProvider.
func TestJVMTarget(t *testing.T) {
	cfg := withStdlib(t)
	dir := t.TempDir()
	libSrc := filepath.Join(dir, "lib.kt")
	if err := os.WriteFile(libSrc, []byte("package a\n\ninline fun twice(f: () -> String) = f() + f()\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	libOut := filepath.Join(dir, "lib")
	if err := driver.Compile([]string{libSrc}, driver.Options{OutDir: libOut, Jobs: 1, ClassPath: cfg.ClassPath, JVMTarget: "11"}); err != nil {
		t.Fatalf("compile library: %v", err)
	}
	app := filepath.Join(dir, "app.kt")
	if err := os.WriteFile(app, []byte("import a.twice\n\nfun f() = twice { \"x\" }\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	cfg.ClassPath = append(cfg.ClassPath, libOut)
	const inlineErr = "cannot inline bytecode built with JVM target 11 into bytecode that is being built with JVM target 1.8"
	for _, tc := range []struct {
		target  string
		wantErr bool
	}{
		{"", false},
		{"1.8", true},
		{"11", false},
		{"17", false},
	} {
		for _, open := range []func(Config) *Session{Open, OpenFacts} {
			c := cfg
			c.JVMTarget = tc.target
			s := open(c)
			m, err := s.Update(context.Background(), []Source{{Path: app}})
			if err != nil {
				s.Close()
				t.Fatalf("target %q: %v", tc.target, err)
			}
			var got bool
			for _, d := range m.Diagnostics {
				if strings.Contains(d.Message, inlineErr) {
					got = true
				} else {
					t.Errorf("target %q: unexpected diagnostic %+v", tc.target, d)
				}
			}
			if got != tc.wantErr {
				t.Errorf("target %q (facts=%v): inline error %v, want %v", tc.target, s.facts, got, tc.wantErr)
			}
			m.Close()
			s.Close()
		}
	}

	s := Open(Config{JVMTarget: "7"})
	defer s.Close()
	if _, err := s.Update(context.Background(), []Source{{Path: app}}); err == nil || !strings.Contains(err.Error(), "unsupported JVM target") {
		t.Errorf("target 7: error %v, want an unsupported JVM target", err)
	}
}

// TestJVMRecordTarget checks that @JvmRecord needs a JVM target of 16 or
// later only if the session sets one, as kotlinc's FirJvmRecordChecker,
// which checks the target only of a session that has one. It checks a
// session with facts: one without checks only the declarations'
// signatures, not their annotations' rules.
func TestJVMRecordTarget(t *testing.T) {
	cfg := withStdlib(t)
	app := filepath.Join(t.TempDir(), "app.kt")
	if err := os.WriteFile(app, []byte("@JvmRecord\ndata class R(val x: Int)\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	const recordErr = "using @JvmRecord is only allowed with -jvm-target 16 or later"
	for _, tc := range []struct {
		target  string
		wantErr bool
	}{
		{"", false},
		{"1.8", true},
		{"11", true},
		{"17", false},
	} {
		c := cfg
		c.JVMTarget = tc.target
		s := OpenFacts(c)
		m, err := s.Update(context.Background(), []Source{{Path: app}})
		if err != nil {
			s.Close()
			t.Fatalf("target %q: %v", tc.target, err)
		}
		var got bool
		for _, d := range m.Diagnostics {
			if strings.Contains(d.Message, recordErr) {
				got = true
			} else {
				t.Errorf("target %q: unexpected diagnostic %+v", tc.target, d)
			}
		}
		if got != tc.wantErr {
			t.Errorf("target %q: record error %v, want %v", tc.target, got, tc.wantErr)
		}
		m.Close()
		s.Close()
	}
}

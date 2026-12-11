package driver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// TestTypeArgsWithoutCall checks that a file with type arguments without
// a call, which kc's parser rejects and kotlinc's grammar accepts, is
// compiled from psi's tree with kotlinc's warnings, while the errors kc's
// parser finds in the rest of such a file are still reported.
func TestTypeArgsWithoutCall(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	for _, tc := range []struct {
		name     string
		src      string
		err      string   // a part of the error kc must report, or "" for none
		warns    []string // the warnings of these names expected, in order
		frontend string   // the frontend, if not $KC_FRONTEND's
	}{{
		// typeArguments/inUnit: an object's name with type arguments.
		name:  "unit",
		src:   "fun use(x: Any?) {}\n\nfun test() {\n    use(Unit<Int>)\n    Unit<Int>?.toString()\n}\n",
		warns: []string{"EXPLICIT_TYPE_ARGUMENTS_IN_PROPERTY_ACCESS_WARNING", "EXPLICIT_TYPE_ARGUMENTS_IN_PROPERTY_ACCESS_WARNING"},
	}, {
		// typeArguments/beforeSamConstructor: a qualifier with type
		// arguments before a SAM constructor.
		name:  "samConstructor",
		src:   "class K<TP> {\n    fun interface I {\n        fun foo()\n    }\n}\n\nfun test() {\n    K<Int>.I { }\n    K<*>.I { }\n}\n",
		warns: []string{"TYPE_ARGUMENTS_NOT_ALLOWED_WARNING", "TYPE_ARGUMENTS_NOT_ALLOWED_WARNING"},
	}, {
		// A static member through a Java class with type arguments.
		name:  "static",
		src:   "fun test() = java.lang.Integer<String>.MAX_VALUE\n",
		warns: []string{"TYPE_ARGUMENTS_NOT_ALLOWED_WARNING"},
	}, {
		// The type arguments of a property access are an error.
		name: "property",
		src:  "val x = 1\n\nfun test() = x<Int>\n",
		err:  "explicit type arguments are not allowed on a property access",
	}, {
		// kc's parser's other errors in such a file: an illegal escape,
		// which the parser finds after the type arguments.
		name: "escapeAfter",
		src:  "fun test() {\n    Unit<Int>\n    val s = \"\\q\"\n}\n",
		err:  "illegal escape",
	}, {
		// A context parameter on the package, which kc's parser reports
		// and psi's tree doesn't keep, so the psi frontend doesn't
		// report it in any file.
		name:     "contextOnPackage",
		src:      "context(s: String)\npackage p\n\nfun test() {\n    Unit<Int>\n}\n",
		err:      "context",
		frontend: "syntax",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "test.kt")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			ws, err := CompileWarnings([]string{p}, Options{Frontend: tc.frontend, OutDir: filepath.Join(dir, "out"), Jobs: 1, ClassPath: []string{lib}})
			switch {
			case tc.err == "" && err != nil:
				t.Fatalf("compile: %v", err)
			case tc.err != "" && err == nil:
				t.Fatalf("no error, want one with %q", tc.err)
			case tc.err != "" && !strings.Contains(err.Error(), tc.err):
				t.Fatalf("got %v, want an error with %q", err, tc.err)
			}
			var got []string
			for _, w := range ws {
				if slices.Contains(tc.warns, w.Name) {
					got = append(got, w.Name)
				}
			}
			if !slices.Equal(got, tc.warns) {
				t.Errorf("warnings %v, want %v", got, tc.warns)
			}
		})
	}
}

// TestCompanionProtectedGeneric checks that a subclass's use of a
// protected member of its superclass's companion is an error, but a
// warning until Kotlin 2.6 where the superclass is generic
// (CallCompanionProtectedNonStaticGeneric, KT-85417).
func TestCompanionProtectedGeneric(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	const src = "abstract class Parent%s {\n    companion object {\n        protected fun log() {}\n    }\n}\n\nclass Child : Parent%s() {\n    fun f() = log()\n}\n"
	for _, tc := range []struct {
		name, params, args string
		err                bool
	}{
		{"plain", "", "", true},
		{"generic", "<T>", "<String>", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "test.kt")
			s := strings.Replace(strings.Replace(src, "%s", tc.params, 1), "%s", tc.args, 1)
			if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
			ws, err := CompileWarnings([]string{p}, Options{OutDir: filepath.Join(dir, "out"), Jobs: 1, ClassPath: []string{lib}})
			if tc.err {
				if err == nil || !strings.Contains(err.Error(), "superclass companion") {
					t.Fatalf("got %v, want SUBCLASS_CANT_CALL_COMPANION_PROTECTED_NON_STATIC", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			if !slices.ContainsFunc(ws, func(w *syntax.Error) bool {
				return w.Name == "SUBCLASS_CANT_CALL_COMPANION_PROTECTED_NON_STATIC_WARNING"
			}) {
				t.Errorf("warnings %v, want SUBCLASS_CANT_CALL_COMPANION_PROTECTED_NON_STATIC_WARNING", ws)
			}
		})
	}
}

// TestUnterminatedCharLiteral checks that a character literal without its
// closing quote on its line is INCORRECT_CHARACTER_LITERAL, as kotlinc's
// lexer has it, also in a file compiled from kotlinc's grammar's tree,
// where its text is 'a) or a lone '.
func TestUnterminatedCharLiteral(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	for _, src := range []string{
		"val e = 'ab\n",
		"fun test(c: Char) {}\nfun f() { test('a) }\n",
		"fun test(c: Char) {}\nfun f() {\n    test('\n}\n",
	} {
		dir := t.TempDir()
		p := filepath.Join(dir, "test.kt")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := CompileWarnings([]string{p}, Options{OutDir: filepath.Join(dir, "out"), Jobs: 1, ClassPath: []string{lib}})
		if err == nil || !strings.Contains(err.Error(), "unterminated character literal") || strings.Contains(err.Error(), "characters in a character literal") || strings.Contains(err.Error(), "empty character literal") {
			t.Errorf("%q: got %v, want only an unterminated character literal", src, err)
		}
	}
}

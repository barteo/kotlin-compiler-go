package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestStringConcat compiles testdata/concat with kotlinc and kc for
// -jvm-target 1.8 (StringBuilder appends), 11 and 17 (StringConcatFactory
// calls) and compares, in each method, the calls that concatenate:
// StringBuilder's, String.valueOf and toString-impl, and each
// StringConcatFactory call's descriptor, recipe and constants.
func TestStringConcat(t *testing.T) {
	srcs := sources(t, "../../testdata/concat")
	// A constant longer than a constant pool string holds, which the
	// recipe can't inline.
	big := filepath.Join(t.TempDir(), "big.kt")
	text := "package cc\n\nfun big(a: Int) = \"" + strings.Repeat("abcdefgh", 9000) + "${a}" + strings.Repeat("é", 100) + "${a}\"\n"
	if err := os.WriteFile(big, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	srcs = append(srcs, big)
	short := func(s string) string {
		if len(s) > 60 {
			return fmt.Sprintf("%q…(%d)", s[:60], len(s))
		}
		return fmt.Sprintf("%q", s)
	}
	describe := func(_ string, in classfile.Insn) string {
		switch {
		case in.Op == classfile.INVOKEDYNAMIC && in.Bootstrap != nil && in.Bootstrap.Owner == "java/lang/invoke/StringConcatFactory":
			var args []string
			for _, a := range in.Bootstrap.Args {
				args = append(args, short(a.Str))
			}
			return fmt.Sprintf("indy %s%s [%s]", in.Name, in.Desc, strings.Join(args, " "))
		case (in.Op == classfile.INVOKEVIRTUAL || in.Op == classfile.INVOKESPECIAL) && in.Owner == "java/lang/StringBuilder":
			return "sb." + in.Name + in.Desc
		case in.Op == classfile.INVOKESTATIC && in.Owner == "java/lang/String" && in.Name == "valueOf":
			return "valueOf" + in.Desc
		case in.Op == classfile.INVOKEVIRTUAL && in.Owner == "java/lang/String" && in.Name == "concat":
			return "concat"
		case in.Op == classfile.INVOKESTATIC && in.Name == "toString-impl":
			return in.Owner + ".toString-impl"
		}
		return ""
	}
	for _, target := range []string{"1.8", "11", "17"} {
		t.Run(target, func(t *testing.T) {
			compareShapes(t, srcs, target, "concat.golden", describe, nil)
		})
	}
}

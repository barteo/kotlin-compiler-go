package kmeta

import (
	"archive/zip"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// TestStdlibReturnValues decodes the return value statuses that kotlinc
// writes into the standard library's metadata, which it compiles with
// -Xreturn-value-checker=full: must-use but for those it marks
// @IgnorableReturnValue; and the returnsResultOf contracts, as of 2.5,
// of let and with, which are must-use but for their lambdas' results.
func TestStdlibReturnValues(t *testing.T) {
	lib, _ := classpath.FindStdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	z, err := zip.OpenReader(lib)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	dump := map[string]string{}
	for _, name := range []string{"kotlin/StandardKt__StandardKt.class", "kotlin/collections/ArrayDeque.class"} {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		info, err := classfile.Parse(data)
		if err != nil || info.Kotlin == nil {
			t.Fatalf("%s: no Kotlin metadata: %v", name, err)
		}
		dump[name] = dumpReturnValues(name, info.Kotlin)
	}
	for _, want := range []string{
		"kotlin/StandardKt__StandardKt.class: fun let 1",
		"kotlin/StandardKt__StandardKt.class: fun let resultOf [0] returned []",
		"kotlin/StandardKt__StandardKt.class: fun with resultOf [1] returned []",
		"kotlin/StandardKt__StandardKt.class: fun also 2",
		"kotlin/StandardKt__StandardKt.class: fun TODO 1",
		"kotlin/StandardKt__StandardKt.class: fun repeat 1",
		"kotlin/StandardKt__StandardKt.class: fun takeIf 1",
		"kotlin/collections/ArrayDeque.class: <init>#0 1",
		"kotlin/collections/ArrayDeque.class: fun addFirst 1",
		"kotlin/collections/ArrayDeque.class: fun removeFirst 2",
		"kotlin/collections/ArrayDeque.class: val size 1",
	} {
		file, _, _ := strings.Cut(want, ":")
		if !strings.Contains(dump[file], want+"\n") {
			t.Errorf("missing %q in\n%s", want, dump[file])
		}
	}
}

// TestReturnValueFlags checks that the flags kc writes read back as the
// statuses they encode, and leave the neighbouring flags alone.
func TestReturnValueFlags(t *testing.T) {
	for _, s := range []ReturnValueStatus{ReturnValueUnspecified, ReturnValueMustUse, ReturnValueIgnorable} {
		f := Function{Flags: FunReturnValue(s) | 1<<15 | 1<<18}
		p := Property{Flags: PropReturnValue(s) | 1<<16 | 1<<19}
		k := Constructor{Flags: CtorReturnValue(s) | 1<<5 | 1<<8}
		if got := fmt.Sprint(f.ReturnValue(), p.ReturnValue(), k.ReturnValue()); got != fmt.Sprint(s, s, s) {
			t.Errorf("status %d: read back %s", s, got)
		}
	}
}

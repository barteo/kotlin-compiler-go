package check

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// companionOptions turns on companion blocks and companion extensions,
// in a compilation that isn't multiplatform, as the driver's.
var companionOptions = Options{
	Features:         langfeat.Set(0).With(langfeat.CompanionBlocks, true).With(langfeat.CompanionExtensions, true),
	NotMultiplatform: true,
}

// checkErrorNamesWith checks src against the standard library with opts
// and returns its errors, one "line:NAME" each, sorted.
func checkErrorNamesWith(t *testing.T, src string, opts Options) []string {
	t.Helper()
	lib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	jdk, err := classpath.FindJDK()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open(jdk, []string{lib})
	if err != nil {
		t.Fatal(err)
	}
	f, errs := syntax.Parse("t.kt", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	ds, err := CheckOptions(context.Background(), []*syntax.File{f}, NewLibrary(cp), 1, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range ds {
		if !d.IsWarning() {
			got = append(got, fmt.Sprintf("%d:%s", d.Pos.Line, d.Name))
		}
	}
	sort.Strings(got)
	return got
}

// TestCompanionErrorNames checks the errors of companion blocks and of
// calls by a class's name through invoke operators, with companion
// blocks on.
func TestCompanionErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		// KT-82456: a class or companion deprecated with level HIDDEN
		// has no invoke operator for a call by its name. Where its
		// constructors can't be called, a class of the name further out
		// is, else the constructor is invisible.
		{"hidden invoke gives way", `
class C2

class Outer {
    class C2 private constructor() {
        @Deprecated("", level = DeprecationLevel.HIDDEN)
        companion object {
            operator fun invoke() { }
        }
    }

    fun test() {
        C2()
    }
}
`, nil},
		{"hidden invoke without another class", `
@Deprecated("", level = DeprecationLevel.HIDDEN)
object O {
    operator fun invoke() { }
}

@Deprecated("", level = DeprecationLevel.HIDDEN)
class B private constructor() {
    companion {
        operator fun invoke() { }
    }
}

class C private constructor() {
    @Deprecated("", level = DeprecationLevel.HIDDEN)
    companion object {
        operator fun invoke() { }
    }
}

interface I {
    @Deprecated("", level = DeprecationLevel.HIDDEN)
    companion object {
        operator fun invoke() { }
    }
}

fun test() {
    O()
    B()
    C()
    I()
}
`, []string{"29:UNRESOLVED_REFERENCE", "30:DEPRECATION_ERROR", "30:INVISIBLE_REFERENCE", "31:INVISIBLE_REFERENCE", "32:UNRESOLVED_REFERENCE"}},
		// The deprecation of a class whose companion block's invoke a
		// call by its name calls, and of a typealias whose object's.
		{"deprecations of implicit invokes", `
@Deprecated("", level = DeprecationLevel.ERROR)
class B private constructor() {
    companion {
        operator fun invoke() { }
    }
}

object Obj {
    operator fun invoke() { }
}

@Deprecated("", level = DeprecationLevel.ERROR)
typealias TObj = Obj

fun test() {
    B()
    TObj()
}
`, []string{"17:DEPRECATION_ERROR", "18:DEPRECATION_ERROR"}},
		// An interface's companion's invoke operator, as I() calls it.
		{"interface companion invoke", `
interface I {
    companion object {
        operator fun invoke(): Int = 1
    }
}

class Outer {
    interface J {
        companion object {
            operator fun invoke(): Int = 1
        }
    }

    fun test() = J() + I()
}

fun test() = I() + Outer.J()
`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrorNamesWith(t, tc.src, companionOptions)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

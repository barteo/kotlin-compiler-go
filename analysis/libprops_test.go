package analysis

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/driver"
)

// TestLibraryPropertyReads checks that a read of a property of the class
// path that Kotlin compiled names the property, as kotlinc resolves it
// and as an import of it names it, not the getter the checker calls: a
// member of an object or a companion, read by an imported name or
// through its owner, and a top-level and a context-parameter property.
// A const val is a field, read as before.
func TestLibraryPropertyReads(t *testing.T) {
	cfg := withStdlib(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lib.kt")
	if err := os.WriteFile(src, []byte(`package lib

class Session

object Ids {
    val List: String = "l"
    var count: Int = 0
    const val BASE = "b"
}

class Rule {
    companion object {
        val SOME_PROPERTY: Int = 1
    }
}

val top: Int = 1

context(s: Session) val String.size2: Int get() = length

fun <T> withSession(block: context(Session) () -> T): T = block(Session())
`), 0o666); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := driver.Compile([]string{src}, driver.Options{OutDir: out, Jobs: 1, ClassPath: cfg.ClassPath}); err != nil {
		t.Fatalf("compile library: %v", err)
	}
	cfg.ClassPath = append(cfg.ClassPath, out)
	r, s := analyzed(t, cfg, `import lib.Ids
import lib.Ids.List
import lib.Rule.Companion.SOME_PROPERTY
import lib.top
import lib.size2
import lib.withSession

fun a(): String = List + Ids.List + SOME_PROPERTY + top + Ids.BASE + Ids.count
fun b(): Int = withSession { "ab".size2 }
`)
	for _, c := range []struct {
		name string
		nth  int
		kind string
		want string
	}{
		{"List", 1, "property", "lib.Ids.List"},
		{"List", 2, "property", "lib.Ids.List"}, // Ids.List
		{"SOME_PROPERTY", 1, "property", "lib.Rule.Companion.SOME_PROPERTY"},
		{"top", 1, "property", "lib.top"},
		{"count", 0, "property", "lib.Ids.count"},
		{"size2", 1, "property", "lib.size2"},
	} {
		f := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", c.name, c.nth))
		sym := symbol(t, r, f.Symbol)
		if sym.Kind != c.kind || sym.QualifiedName != c.want {
			t.Errorf("%s #%d: %s %s, want %s %s", c.name, c.nth, sym.Kind, sym.QualifiedName, c.kind, c.want)
		}
	}
	// A var's accessors are still its getter and setter.
	if f := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", "count", 0)); len(f.Accessors) != 2 {
		t.Errorf("count: accessors %+v, want the getter and setter", f.Accessors)
	}
}

// TestBuiltinMemberReads checks that a read of a member the checker builds
// in names the standard library's property, as kotlinc resolves it:
// kotlin.String's length and the extension property kotlin.code of Char;
// and that a read of a mapped collection's property is of the receiver's
// built-in class, MutableList's size, which the built-ins declare.
func TestBuiltinMemberReads(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun foo() = "".length + mutableListOf<Int>().size + 'a'.code + listOf(1).size
`)
	for _, c := range []struct {
		name, want, owner string
	}{
		{"length", "kotlin.String.length", "kotlin/String"},
		{"code", "kotlin.code", ""},
	} {
		f := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", c.name, 0))
		sym := symbol(t, r, f.Symbol)
		if sym.Kind != "property" || sym.QualifiedName != c.want || sym.Owner != c.owner {
			t.Errorf("%s: %s %s of %q, want property %s of %q", c.name, sym.Kind, sym.QualifiedName, sym.Owner, c.want, c.owner)
		}
	}
	for i, want := range []string{"kotlin/collections/MutableList", "kotlin/collections/List"} {
		f := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", "size", i))
		if len(f.Accessors) == 0 || f.Accessors[0].OwnerClassID != want {
			t.Errorf("size #%d: accessors %+v, want a getter of %s", i, f.Accessors, want)
		}
	}
}

// TestJavaReceiverMemberReads checks that a read of a mapped collection's
// property on a Java class, SimpleEntry(k, v).key, reads the member of
// that class, as FIR gives a Java class its own, overriding or inherited.
func TestJavaReceiverMemberReads(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `fun f(e: java.util.AbstractMap.SimpleEntry<String, Int>, l: java.util.ArrayList<Int>, m: Map.Entry<String, Int>) = e.key + l.size + m.value
`)
	for _, c := range []struct{ name, want string }{
		{"key", "java/util/AbstractMap.SimpleEntry"},
		{"size", "java/util/ArrayList"},
		{"value", "kotlin/collections/Map.Entry"},
	} {
		f := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", c.name, 0))
		if len(f.Accessors) == 0 || f.Accessors[0].OwnerClassID != c.want {
			t.Errorf("%s: accessors %+v, want a getter of %s", c.name, f.Accessors, c.want)
		}
	}
}

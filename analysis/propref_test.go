package analysis

import "testing"

// TestPropertyReferences checks that a callable reference to a property
// names the property, as kotlinc resolves it, whether its expected type
// is a function type, Notification::isError passed to filter, or one of
// kotlin.reflect's, ::fallback passed as a KProperty0: of an extension
// property, a member and a top-level one. A function's reference is its
// call, as before.
func TestPropertyReferences(t *testing.T) {
	r, s := analyzed(t, withStdlib(t), `import kotlin.reflect.KProperty0

class Notification(val level: Int)

private val Notification.isError: Boolean
    get() = level == 2

val top = 1

class Holder {
    private val fallback: Int = 42
    fun take(p: KProperty0<Int>) = p.get()
    fun use() = take(::fallback)
}

fun Notification.isOk() = level == 0

fun errors(ns: List<Notification>) = ns.filter(Notification::isError) + ns.filter(Notification::isOk)
fun levels(ns: List<Notification>) = ns.map(Notification::level)
fun tops() = listOf(::top).map { it.get() }
`)
	for _, c := range []struct{ ref, want string }{
		{"Notification::isError", "isError"},
		{"Notification::level", "Notification.level"},
		{"::fallback", "Holder.fallback"},
		{"::top", "top"},
	} {
		f := fact(t, r, at(t, s, "CALLABLE_REFERENCE_EXPRESSION", c.ref, 0))
		if f.Symbol == 0 {
			t.Errorf("%s: no symbol", c.ref)
			continue
		}
		if sym := symbol(t, r, f.Symbol); sym.Kind != "property" || sym.QualifiedName != c.want {
			t.Errorf("%s: %s %s, want property %s", c.ref, sym.Kind, sym.QualifiedName, c.want)
		}
	}
	if f := fact(t, r, at(t, s, "CALLABLE_REFERENCE_EXPRESSION", "Notification::isOk", 0)); f.Call == nil || f.Symbol != 0 {
		t.Errorf("Notification::isOk: call %v, symbol %d, want the call of isOk", f.Call, f.Symbol)
	}
}

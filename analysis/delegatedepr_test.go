package analysis

import "testing"

// TestDelegateDeprecation checks that the delegate of a property, local
// or member, whose getValue or setValue is deprecated has the
// deprecation, which kotlinc reports on it.
func TestDelegateDeprecation(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `import kotlin.reflect.KProperty
class S
@Deprecated("get") operator fun S.getValue(t: Any?, p: KProperty<*>) = 1
@Deprecated("set") operator fun S.setValue(t: Any?, p: KProperty<*>, v: Int) {}
class T
operator fun T.getValue(t: Any?, p: KProperty<*>) = 1
fun f(s: S, t: T) {
    val a by s
    val b by t
}
class C(s: S) {
    var c by s
}
`)
	if f := fact(t, r, at(t, s, "PROPERTY_DELEGATE", "by s", 0)); f.Deprecated == nil || *f.Deprecated != "get" {
		t.Errorf("local a's delegate: deprecated %v, want get", f.Deprecated)
	}
	n := at(t, s, "PROPERTY_DELEGATE", "by t", 0)
	if f, ok := r.Fact(ElementID{n.ContainingFile().ID(), n.ID()}); ok && f.Deprecated != nil {
		t.Errorf("local b's delegate: deprecated %q, want none", *f.Deprecated)
	}
	if f := fact(t, r, at(t, s, "PROPERTY_DELEGATE", "by s", 1)); f.Deprecated == nil || *f.Deprecated != "get" {
		t.Errorf("member var c's delegate: deprecated %v, want get", f.Deprecated)
	}
}

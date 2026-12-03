package analysis

import "testing"

// TestMemberImportNames checks that the name an import of a member ends
// with refers to the member, as FIR resolves it: a Java class's static
// field or method, inherited ones too (GregorianCalendar.YEAR is
// Calendar's), and a property or function of an object, of the sources
// or compiled from Kotlin: the property, not its getter.
func TestMemberImportNames(t *testing.T) {
	r, s := analyzed(t, withJDK(t), `package p

import java.util.GregorianCalendar.YEAR
import java.util.GregorianCalendar.getInstance
import java.lang.Math.max
import p.O.prop
import p.O.fn
import kotlin.time.Duration.Companion.ZERO
import kotlin.random.Random.Default.nextBits

object O {
    val prop = 1
    fun fn() = 2
}

fun f() = YEAR + getInstance().hashCode() + max(prop, fn()) + ZERO.hashCode() + nextBits(1)
`)
	for _, c := range []struct{ name, want string }{
		{"YEAR", "java.util.Calendar.YEAR"},
		{"getInstance", "java.util.Calendar.getInstance"},
		{"max", "java.lang.Math.max"},
		{"prop", "p.O.prop"},
		{"fn", "p.O.fn"},
		{"ZERO", "kotlin.time.Duration.Companion.ZERO"},
		{"nextBits", "kotlin.random.Random.Default.nextBits"},
	} {
		n := at(t, s, "REFERENCE_EXPRESSION", c.name, 0)
		if !n.Parent().Parent().Import().Valid() {
			t.Fatalf("%s: the first is not the import's name", c.name)
		}
		f, _ := r.Fact(ElementID{n.ContainingFile().ID(), n.ID()})
		if f.Symbol == 0 {
			t.Errorf("%s: no symbol", c.name)
			continue
		}
		if sym := symbol(t, r, f.Symbol); sym.QualifiedName != c.want {
			t.Errorf("%s: symbol %s, want %s", c.name, sym.QualifiedName, c.want)
		}
	}
}

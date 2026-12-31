// DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES: one member
// inherited from several supertypes whose parameter names differ.

interface A { fun foo(x: Int) }
interface B { fun foo(y: Int) }
interface SameAsA { fun foo(x: Int) }

interface C : A, B // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class D : A, B // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
interface Same : A, SameAsA

open class Impl { open fun foo(q: Int) {} }
class FromClass : Impl(), A // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES

interface Sub : A
interface Through : Sub, B // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
interface Redundant : Sub, A
interface FromC : C

interface Overrides : A, B {
    override fun foo(x: Int) // PARAMETER_NAME_CHANGED_ON_OVERRIDE
}

interface G1 { fun <T> bar(a: T, b: Int) }
interface G2 { fun <T> bar(a: T, c: Int) }
interface G3 : G1, G2 // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES

// The built-in types' and the libraries' members, by their Kotlin names.
interface NCmp { fun compareTo(o: Int): Int }
abstract class NCmpBoth : Comparable<Int>, NCmp // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
interface NCmpSame { fun compareTo(other: Int): Int }
abstract class NCmpSameBoth : Comparable<Int>, NCmpSame
interface NCs { fun get(i: Int): Char }
abstract class NCsBoth : CharSequence, NCs // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NCsOwn : CharSequence, NCs { override fun get(index: Int) = 'a' } // PARAMETER_NAME_CHANGED_ON_OVERRIDE
interface NCsSame { fun get(index: Int): Char }
abstract class NCsSameBoth : CharSequence, NCsSame
interface NRo { fun getValue(a: Any?, b: kotlin.reflect.KProperty<*>): Int }
abstract class NRoBoth : kotlin.properties.ReadOnlyProperty<Any?, Int>, NRo // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
interface NMap { fun get(k: String): Int? }
abstract class NMapBoth : Map<String, Int>, NMap // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES

// equals, which each supertype listed brings, Any's if it doesn't
// override it.
interface NEq { override fun equals(o: Any?): Boolean } // PARAMETER_NAME_CHANGED_ON_OVERRIDE
interface NEq2 { override fun equals(other: Any?): Boolean }
interface NEq3 { override fun equals(x: Any?): Boolean } // PARAMETER_NAME_CHANGED_ON_OVERRIDE
interface NEqSub : NEq
open class NBase
open class NBaseEq { override fun equals(y: Any?) = true } // PARAMETER_NAME_CHANGED_ON_OVERRIDE
abstract class NEqJava : NEq, Runnable // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NEqAny : Any(), NEq // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NEqBase : NBase(), NEq // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NEqAlone : NEq
abstract class NEqTwo : NEq, NEq2 // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NEqThrough : NEq, NEqSub
abstract class NEqThree : NEq, NEq3 // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NEqClass : NBaseEq(), NEq2 // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NEqClassAlone : NBaseEq()
abstract class NEqOwn : NEq { override fun equals(other: Any?) = true } // PARAMETER_NAME_CHANGED_ON_OVERRIDE
abstract class NEqLib : AbstractList<Int>(), NEq // DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
abstract class NEqJavaClass : java.util.AbstractList<Int>(), NEq
interface NEqIface : NEq2, Runnable
interface NHash { override fun hashCode(): Int }
abstract class NHashJava : NHash, Runnable

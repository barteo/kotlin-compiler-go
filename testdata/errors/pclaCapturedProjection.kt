// A member's result of a projected type argument of a builder's
// variable is K2's captured type, not the variable: its members don't
// fix the variable on demand, and are unresolved (KT-71843). The
// variable is then inferred from all the constraints.

class TypeVariableOwner<T, CT> {
    fun constrain(subtypeValue: T) {}
    fun provide(): CT = null!!
}

fun <OT> pclaOut(lambda: (TypeVariableOwner<OT, out OT>) -> Unit): OT = null!!
fun <OT> pclaIn(lambda: (TypeVariableOwner<OT, in OT>) -> Unit): OT = null!!
fun <OT> pclaStar(lambda: (TypeVariableOwner<OT, *>) -> Unit): OT = null!!

interface BaseType
class ScopeOwner : BaseType {
    fun function() {}
}
object Interloper : BaseType

fun test() {
    val a: BaseType = pclaOut { o ->
        o.constrain(ScopeOwner())
        o.provide().function() // ERROR unresolved reference: function
        o.constrain(Interloper)
    }
    val b: BaseType = pclaIn { o ->
        o.constrain(ScopeOwner())
        o.provide().function() // ERROR unresolved reference: function
        o.constrain(Interloper)
    }
    val c: BaseType = pclaStar { o ->
        o.constrain(ScopeOwner())
        o.provide().function() // ERROR unresolved reference: function
        o.constrain(Interloper)
    }
}

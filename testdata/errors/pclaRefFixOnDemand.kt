// A bound callable reference fixes a builder's variable on demand, as a
// member access does: the constraints after it must fit the fixed type.

class TypeVariableOwner<T> {
    fun constrain(subtypeValue: T) {}
    fun provide(): T = null!!
}

fun <OT> pcla(lambda: (TypeVariableOwner<OT>) -> Unit): OT = null!!

interface BaseType
class ScopeOwner : BaseType {
    fun memberFunction() {}
    val property: Int = 1
}
object Interloper : BaseType

fun ScopeOwner.extensionFunction() {}

fun test() {
    val a = pcla { otvOwner ->
        otvOwner.constrain(ScopeOwner())
        otvOwner.provide()::memberFunction
        otvOwner.constrain(Interloper) // ERROR type mismatch
    }
    val b = pcla { otvOwner ->
        otvOwner.constrain(ScopeOwner())
        otvOwner.provide()::extensionFunction
        otvOwner.provide()::property
    }
}

fun use(s: ScopeOwner) {}
fun check() {
    use(pcla { otvOwner ->
        otvOwner.constrain(ScopeOwner())
        otvOwner.provide()::property
    })
}

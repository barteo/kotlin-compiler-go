// A smart-cast value of a builder's variable's type is the cast's type
// and the variable's, which its member fixes on demand; an index in a
// safe call chain on such a value is safe once the variable is fixed.

class TypeVariableOwner<T> {
    fun constrain(subtypeValue: T) {}
    fun provide(): T = null!!
    val instance: T = null!!
}

fun <OT> pcla(lambda: (TypeVariableOwner<OT>) -> Unit): OT = null!!
fun <OT> pclaN(lambda: (TypeVariableOwner<OT>?) -> Unit): OT = null!!

interface BaseType
interface IntersectionArgument
object Index
object Value

open class ScopeOwner : BaseType {
    fun function() {}
    operator fun get(index: Index): Value = Value
}

object Interloper : BaseType

fun smartCast() {
    pcla { otvOwner ->
        otvOwner.constrain(ScopeOwner())
        val otvValue = otvOwner.provide()
        if (otvValue is IntersectionArgument) {
            otvValue.function()
        }
        otvOwner.constrain(Interloper) // ERROR type mismatch: inferred type is Interloper but ScopeOwner was expected
    }
}

fun safeIndex() {
    pclaN { otvOwner ->
        otvOwner?.constrain(ScopeOwner())
        otvOwner?.instance[Index]
        otvOwner?.constrain(Interloper) // ERROR type mismatch: inferred type is Interloper but ScopeOwner was expected
    }
}

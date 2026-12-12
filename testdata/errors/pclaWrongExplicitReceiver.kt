// An extension call on a builder's variable that needs another receiver
// contradicts the variable's constraints, as in K2 (KT-63648): the
// receiver is reported as the extension's argument, and the builder's
// system is failed for the synthetic calls after it. The variable is
// still inferred from the other constraints.

class TargetType
class DifferentType

fun DifferentType.consumeDifferentTypeReceiver() {}

class Buildee<TV> {
    fun setTypeVariable(value: TV) { storage = value }
    fun getTypeVariable(): TV = storage
    private var storage: TV = null!!
}

fun <PTV> build(instructions: Buildee<PTV>.() -> Unit): Buildee<PTV> = null!!

fun test(f: Boolean) {
    val a = build {
        setTypeVariable(TargetType())
        getTypeVariable().consumeDifferentTypeReceiver() // ERROR inferred type is TargetType but DifferentType was expected
    }
    val exact: Buildee<TargetType> = a
    build {
        setTypeVariable(TargetType())
        val x = getTypeVariable()
        x.consumeDifferentTypeReceiver() // ERROR inferred type is TargetType but DifferentType was expected
        val y = if (f) getTypeVariable() else TargetType() // ERROR inferred type is TargetType but K was expected
    }
}

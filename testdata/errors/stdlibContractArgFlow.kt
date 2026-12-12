// kotlinc: -Xcollection-literals
// What a call's contract implies once it returns holds for the arguments
// after it, as a cast's smart cast does.
import kotlin.contracts.*

@OptIn(ExperimentalContracts::class)
fun checkList(x: Any?) {
    contract { returns() implies (x is List<*>) }
    x as List<*>
}

fun callWithTwoArgs(a: Any, b: Any) {}
fun idd(a: Any) = a
fun <T> gen(a: T, b: Any) {}

fun direct(y: Any) { callWithTwoArgs(checkList(y), y.size) }
fun nested(y: Any) { callWithTwoArgs(idd(checkList(y)), y.size) }
fun generic(y: Any) { callWithTwoArgs(listOf(checkList(y)), y.size) }
fun required(y: Any) { callWithTwoArgs(require(y is List<*>), y.size) }
fun literal(y: Any) { callWithTwoArgs([checkList(y)], y.size) }
fun literalGeneric(y: Any) { gen([checkList(y)], y.size) }

fun notYet(y: Any) {
    callWithTwoArgs(y.size, checkList(y)) // ERROR unresolved reference: size
}

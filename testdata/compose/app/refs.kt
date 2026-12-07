package app

import androidx.compose.runtime.Composable
import lib.Box
import lib.Runs
import lib.Text
import lib.Twice

// References to composables, passed where composable lambdas are
// expected: kotlinc's plugin makes each a remembered function reference,
// whose invoke passes its changed flags on to the composable.
@Composable
fun RefTarget() {
    Runs.hit("ref target")
    Text("ref target")
}

@Composable
fun RefItem(n: Int) {
    Text("ref item $n")
}

class RefHolder(val prefix: String) {
    @Composable
    fun Line(n: Int) {
        Text("$prefix line $n")
    }
}

@Composable
fun RunRef(f: @Composable (Int) -> Unit, n: Int) {
    f(n)
}

@Composable
fun Refs(n: Int) {
    Box("refs", ::RefTarget)
    Twice(::RefItem)
    RunRef(::RefItem, n)
    val h = RefHolder("held")
    RunRef(h::Line, n)
    Twice(RefHolder("twice")::Line)
    ValueRefs(n)
    Casts(::RefTarget)
    Casts(castLambda)
}

// Casts to composable function types, whose JVM types are the FunctionNs
// that take the Composer and the change flags too: a composable lambda
// or reference casts to its own, and not to another's.
val castLambda: @Composable () -> Unit = { Text("cast lambda") }

@Composable
fun Casts(item: Any) {
    val f = item as @Composable () -> Unit
    f()
    Text("cast ${item is @Composable () -> Unit} ${item as? @Composable (Int) -> Unit == null}")
}

// References without a composable function type expected: as kotlinc's
// plugin types them, KComposableFunctionN, which a composable invokes and
// which is a composable function type.
val inferredRef = ::RefItem
val storedRef: @Composable (Int) -> Unit = ::RefItem

fun plainRef() = ::RefTarget

@Composable
fun RefPair(a: Int, label: String) {
    Text("ref pair $a $label")
}

@Composable
fun ValueRefs(n: Int) {
    val r = ::RefItem
    r(n)
    inferredRef(n + 10)
    storedRef(n + 20)
    plainRef()()
    val pair = ::RefPair
    pair(n, "p")
    Twice(r)
    // A bound reference, and an unbound one, whose invoke takes the
    // object first.
    val b = RefHolder("bound")::Line
    b(n)
    val u = RefHolder::Line
    u(RefHolder("unbound"), n)
    RunRef(inferredRef, n + 30)
    val any: Any = ::RefItem
    Text("ref is a KFunction ${any is kotlin.reflect.KFunction<*>}")
}

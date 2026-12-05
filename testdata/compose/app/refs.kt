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
}

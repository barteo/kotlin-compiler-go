package app

import androidx.compose.runtime.Composable
import lib.Box
import lib.Runs
import lib.Text

// Local composables: static methods of the file's class, which take the
// captured values first, and are never restartable.
@Composable
fun Locals(label: String, n: Int) {
    @Composable
    fun Line(i: Int, suffix: String = "!") {
        Runs.hit("local line $i")
        Text("$label local $i$suffix")
    }

    @Composable
    fun Count(): Int {
        if (n > 3) return n * 10
        Text("count $n")
        return n
    }

    @Composable
    fun Int.Twice() {
        Line(this)
        Line(this + 1, "?")
    }

    Line(n)
    Text("counted ${Count()}")
    n.Twice()
    Box("local box") { Line(0) }
}

// A non-composable function's local composable, which a lambda calls.
fun localContent(prefix: String): @Composable () -> Unit {
    @Composable
    fun Show() {
        Text("$prefix shown")
    }
    return { Show() }
}

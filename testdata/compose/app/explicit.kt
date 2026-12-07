package app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.ExplicitGroupsComposable
import androidx.compose.runtime.currentComposer
import androidx.compose.runtime.remember
import lib.Text

// @ExplicitGroupsComposable functions, as kotlinc's plugin compiles them:
// with no groups of their own, nor of their conditional code, which runs
// in their callers' groups; their loops and the calls of inline
// composables keep theirs.
@Composable
fun Says(s: String): Boolean {
    Text(s)
    return true
}

@Composable
@ExplicitGroupsComposable
fun ExplicitFlows(k: Int, s: String?, n: Int) {
    when (k) {
        1 -> Text("one")
        2 -> Text("two")
        else -> {}
    }
    if (k > 0 && Says("and")) Text("both")
    val r = remember { k * 3 }
    for (i in 0 until n) Text("i $i")
    s?.let { Text("let $it") }
    Text("r $r")
    if (k > 5) return
    Text("end $n")
}

@Composable
@ExplicitGroupsComposable
inline fun ExplicitGroup(key: Int, content: @Composable () -> Unit) {
    currentComposer.startReplaceGroup(key)
    content()
    currentComposer.endReplaceGroup()
}

@Composable
@ExplicitGroupsComposable
fun Doubled(n: Int): Int = n * 2

@Composable
fun Explicit(n: Int) {
    ExplicitFlows(2, null, n)
    ExplicitFlows(9, "s", n)
    ExplicitGroup(77) { Text("in $n") }
    Text("doubled ${Doubled(n)}")
}

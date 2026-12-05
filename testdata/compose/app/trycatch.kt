package app

import androidx.compose.runtime.Composable
import lib.Runs
import lib.Text

// Composable calls in catch and finally blocks, which the plugin leaves
// without groups, and a return past a finally that calls a composable,
// whose groups end before the finally runs.
@Composable
fun Caught(n: Int) {
    try {
        if (n > 3) error("big $n")
        println("try $n")
    } catch (e: IllegalStateException) {
        Runs.hit("caught $n")
        Text("caught ${e.message}")
    } finally {
        Text("finally $n")
    }
}

@Composable
fun Early(n: Int): String {
    try {
        if (n > 3) return "early $n"
        println("not early $n")
    } finally {
        Text("early finally $n")
    }
    return "late $n"
}

@Composable
fun Loops(n: Int) {
    for (i in 0..n) {
        try {
            if (i == 1) continue
            if (i == 3) break
            println("loop $i")
        } finally {
            Text("loop finally $i")
        }
    }
}

@Composable
fun TryCatch(n: Int) {
    Caught(n)
    Text(Early(n))
    Loops(n)
}

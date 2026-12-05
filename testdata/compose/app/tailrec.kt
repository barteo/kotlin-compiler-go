package app

import androidx.compose.runtime.Composable
import lib.Text

// Tail-recursive composables, which the plugin never turns into loops.
@Composable
tailrec fun Sum(n: Int, acc: Int = 0): Int = if (n == 0) acc else Sum(n - 1, acc + n)

@Composable
tailrec fun Countdown(n: Int) {
    Text("countdown $n")
    if (n > 0) Countdown(n - 1)
}

@Composable
fun Tailrecs(n: Int) {
    Text("sum ${Sum(n)}")
    Countdown(n)
}

package app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import lib.ForEach
import lib.Measure
import lib.Row
import lib.Runs
import lib.Text

// Returns from the lambdas of inline composables, which end the groups
// that the inline functions opened, nodes too, to the marker that the
// function or lambda they return from took, as kotlinc's plugin does.
@Composable
fun RowReturn(n: Int) {
    Row {
        if (n > 3) return
        Text("row return $n")
    }
    Text("after row return")
}

// From nested inline composables, in a group of a branch.
@Composable
fun NestedReturn(n: Int, k: Int) {
    if (k == 0 || n > 3) {
        Row {
            Text("nested $n $k")
            ForEach(listOf(1, 2, 3)) { i ->
                Row {
                    if (i == n + k) return
                    Text("nested item $i")
                }
            }
        }
    }
    Runs.hit("nested tail")
    Text("after nested")
}

// To composable lambdas that inline composables invoke.
@Composable
fun LabeledReturn(n: Int, k: Int) {
    ForEach(listOf(1, 2, 3)) each@{ i ->
        Row {
            if (i == n - k) return@each
            Text("labeled $i")
        }
        Text("labeled tail $i")
    }
    Row outer@{
        Row {
            if (k == 1) return@outer
            Text("inner")
        }
        Text("outer tail")
    }
}

// Out of key(), and across it.
@Composable
fun KeyReturn(n: Int, k: Int) {
    key(n) {
        Text("keyed $n")
        if (k == 1) return
        Row {
            if (n > 3) return
            Text("keyed row")
        }
    }
    Text("after keyed")
}

// With a value, from a function that returns one.
@Composable
fun ValueReturn(n: Int): String {
    Measure {
        if (n > 3) return "early $n"
        Text("measured")
    }
    return "late $n"
}

// From the body of an inline composable, which its copies return from,
// and from its caller's lambda.
@Composable
inline fun Guarded(n: Int, content: @Composable () -> Unit) {
    Row {
        if (n == 5) return
        content()
    }
    Text("guarded tail")
}

@Composable
fun GuardReturn(n: Int, k: Int) {
    Guarded(n) {
        if (k == 1) return
        Text("guarded $n")
    }
    Text("after guarded")
}

// From a composable lambda, and a composable getter.
val lambdaReturn: @Composable (Int) -> Unit = l@{ n ->
    Row {
        if (n > 3) return@l
        Text("lambda $n")
    }
    Text("lambda tail")
}

val Int.rowLabel: String
    @Composable get() {
        Row {
            if (this > 3) return "big"
        }
        return "small"
    }

// key() leaves out spread arrays of keys, as kotlinc's plugin does, and
// doesn't evaluate them.
fun spreadKeys(n: Int): Array<Any> = error("evaluated $n")

@Composable
fun SpreadKey(n: Int) {
    for (i in listOf(n % 2, 1 - n % 2)) {
        key(i, *spreadKeys(n)) {
            Runs.hit("spread $i")
            Text("spread $i $n")
        }
    }
}

@Composable
fun Jumps(n: Int, k: Int) {
    RowReturn(n)
    NestedReturn(n, k)
    LabeledReturn(n, k)
    KeyReturn(n, k)
    Text(ValueReturn(n))
    GuardReturn(n, k)
    lambdaReturn(n)
    Text("label ${n.rowLabel}")
    SpreadKey(n)
}

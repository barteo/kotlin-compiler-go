package app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import lib.Runs
import lib.Text

// @JvmStatic composables. An object's is a static method, whose restart
// lambda calls it again without the object; a companion's is the
// companion's method, which a static method of its class calls.
object Statics {
    @JvmStatic
    @Composable
    fun Shown(label: String, n: Int = 1) {
        Runs.hit("static $label")
        Text("static $label $n")
    }

    // Reads state of its own, so it restarts alone when the state changes.
    @JvmStatic
    @Composable
    fun Counted(count: State<Int>) {
        Text("static count ${count.value}")
    }
}

class WithStatics {
    companion object {
        @JvmStatic
        @Composable
        fun Made(label: String, n: Int = 3) {
            Runs.hit("companion $label")
            Text("companion $label $n")
        }

        @JvmStatic
        @Composable
        fun Counted(count: State<Int>) {
            Text("companion count ${count.value}")
        }
    }
}

// As with kotlinc, a composable annotated @JvmOverloads has no overloads:
// its default values are its own.
@JvmOverloads
@Composable
fun Overloaded(label: String, n: Int = 2, suffix: String = "!") {
    Text("overloaded $label $n$suffix")
}

class Overloads(val prefix: String) {
    @JvmOverloads
    @Composable
    fun Show(label: String, n: Int = 4) {
        Text("$prefix overloads $label $n")
    }
}

// A value class's composables are static methods that take the underlying
// value first, which their restart lambdas capture.
@JvmInline
value class Meter(val v: Int) {
    @Composable
    fun Show(label: String) {
        Runs.hit("meter $label")
        Text("meter $label $v")
    }

    @Composable
    fun Counted(count: State<Int>) {
        Text("meter $v count ${count.value}")
    }
}

@JvmInline
value class Tag(val s: String) {
    @Composable
    fun Show(n: Int, suffix: String = "#") {
        Runs.hit("tag $s")
        Text("tag $s $n$suffix")
    }
}

@Composable
fun JvmStatics(n: Int, count: State<Int>) {
    Statics.Shown("a", n)
    Statics.Shown("b")
    Statics.Counted(count)
    WithStatics.Made("c", n)
    WithStatics.Made("d")
    WithStatics.Counted(count)
    Overloaded("e")
    Overloaded("f", n, "?")
    Overloads("o").Show("g")
    Meter(n).Show("h")
    Meter(7).Counted(count)
    Tag("i").Show(n)
    Tag("j").Show(n, "*")
}

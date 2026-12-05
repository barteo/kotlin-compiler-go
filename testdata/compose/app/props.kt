package app

import androidx.compose.runtime.Composable
import lib.Runs
import lib.Text
import kotlin.reflect.KProperty

// Composable properties without getters' bodies, of interfaces and
// abstract classes, and their overrides.
interface Titled {
    val title: String
        @Composable get

    // An interface's composable getter and function with bodies: default
    // methods, with DefaultImpls forwarders.
    val subtitle: String
        @Composable get() = "sub of $title"

    @Composable
    fun ShowTitle(suffix: String = "!") {
        Runs.hit("show title")
        Text("$title$suffix / $subtitle")
    }
}

abstract class Figure {
    abstract val name: String
        @Composable get

    // Open members are not restartable, and their bodies run in groups.
    open val area: Int
        @Composable get() = 0

    @Composable
    open fun Describe() {
        Text("$name area $area")
    }
}

class Block(val side: Int) : Figure(), Titled {
    override val name: String
        @Composable get() = "square $side"

    override val area: Int
        @Composable get() = side * side

    override val title: String
        @Composable get() = "titled $side"
}

open class Ring(val r: Int) : Figure() {
    override val name: String
        @Composable get() = "circle $r"

    @Composable
    override fun Describe() {
        super.Describe()
        Text("circle ${super.area}")
    }
}

// Inline composable getters, which callers copy.
class Gauge(val v: Int) {
    val level: String
        @Composable inline get() = if (v > 3) "high" else "low"
}

// A local property delegated to a composable getValue. (kotlinc 2.5.0
// crashes on a class's.)
class Remembered(val s: String) {
    @Composable
    operator fun getValue(thisRef: Any?, property: KProperty<*>): String = "$s of ${property.name}"
}

// A value class's composable getter.
@JvmInline
value class Metres(val m: Int) {
    val shown: String
        @Composable get() = "$m m"
}

@Composable
fun Props(n: Int) {
    val s = Block(n)
    s.Describe()
    s.ShowTitle()
    s.ShowTitle("?")
    val t: Titled = s
    Text(t.title + " " + t.subtitle)
    Ring(n).Describe()
    Text(Gauge(n).level)
    val local by Remembered("local")
    Text(local)
    Text(Metres(n).shown)
}

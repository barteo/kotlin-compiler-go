// Composables with bodies in interfaces compiled without JVM default
// methods (-jvm-default=disable): their bodies are in DefaultImpls
// classes, which the classes that implement them call, as kotlinc's.
import androidx.compose.runtime.Composable
import androidx.compose.runtime.mutableIntStateOf
import lib.Text
import lib.drive
import ndlib.Panel

interface Shape {
    val name: String

    @Composable
    fun Show(n: Int) {
        Text("$name $n")
    }

    @Composable
    fun Twice(n: Int, s: String = "d") {
        Show(n)
        Text(s)
    }

    val label: String
        @Composable get() = "label $name"

    @Composable
    fun String.Tag(k: Int) {
        Text("$this tag $k $name")
    }

    val Int.boxed: String
        @Composable get() = "[$this $name]"

    @Composable
    fun Sum(vararg xs: Int): Int = xs.sum()
}

// Its DefaultImpls class forwards the bodies it inherits.
interface Fancy : Shape {
    @Composable
    fun Fancy(n: Int) {
        Show(n * 10)
        "f".Tag(n)
    }

    @Composable
    override fun Show(n: Int) {
        Text("fancy $name")
        super.Show(n)
    }
}

abstract class Base : Fancy

class Square : Base() {
    override val name = "square"
}

class Circle : Fancy {
    override val name = "circle"

    @Composable
    override fun Twice(n: Int, s: String) {
        Text("circle twice $s")
        super.Twice(n, s)
    }
}

@Composable
fun Use(s: Shape, n: Int) {
    s.Show(n)
    s.Twice(n)
    s.Twice(n, "x")
    Text(s.label)
    with(s) {
        "t".Tag(n)
        Text(n.boxed)
    }
    Text("sum ${s.Sum(1, n)}")
    if (s is Fancy) s.Fancy(n)
}

// The library's.
class Card : Panel {
    override val title = "card"
}

class LoudCard : Panel {
    override val title = "loud"

    @Composable
    override fun Show(n: Int) {
        Text("loud!")
        super.Show(n)
    }
}

@Composable
fun UsePanel(p: Panel, n: Int) {
    p.Show(n)
    p.Twice(n)
    Text(p.label)
    with(p) { "t".Tag(n) }
}

fun main() {
    val n = mutableIntStateOf(1)
    drive(listOf({ println("-- n"); n.intValue = 2 }, { println("-- nothing") })) {
        Use(Square(), n.intValue)
        Use(Circle(), 3)
        UsePanel(Card(), n.intValue)
        UsePanel(LoudCard(), 4)
    }
}

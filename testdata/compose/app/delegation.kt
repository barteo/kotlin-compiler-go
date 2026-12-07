package app

import androidx.compose.runtime.Composable
import lib.BaseStyled
import lib.Runs
import lib.Styled
import lib.Text

// Composables of interfaces that classes delegate: as with kotlinc, a
// delegated composable is a composable member that calls the delegate's,
// with a restart group in a final class, a replace group in an open one,
// and the class's stability counts the delegate's field.
interface Outline {
    @Composable
    fun Draw(label: String)

    val area: Int
        @Composable get

    @Composable
    fun Sum(vararg xs: Int): Int
}

class Plate(val side: Int) : Outline {
    @Composable
    override fun Draw(label: String) {
        Runs.hit("plate $label")
        Text("plate $label $side")
    }

    override val area: Int
        @Composable get() = side * side

    @Composable
    override fun Sum(vararg xs: Int): Int = xs.sum() + side
}

class WrappedOutline(s: Outline) : Outline by s

open class OpenWrappedOutline(val s: Outline) : Outline by s

// Member extensions, whose delegated members call the delegate's on
// their receivers.
interface Marks {
    @Composable
    fun String.Mark(n: Int)

    val String.marked: String
        @Composable get
}

class Marker(val tag: String) : Marks {
    @Composable
    override fun String.Mark(n: Int) {
        Runs.hit("mark $this")
        Text("$tag $this $n")
    }

    override val String.marked: String
        @Composable get() = "[$this $tag]"
}

class WrappedMarks(m: Marks) : Marks by m

open class OpenWrappedMarks(m: Marks) : Marks by m

// Context parameters, which the delegated member passes on, as the
// restart group's lambda does.
interface Contextual {
    context(prefix: String)
    @Composable
    fun Say(n: Int)
}

class Sayer : Contextual {
    context(prefix: String)
    @Composable
    override fun Say(n: Int) {
        Runs.hit("say $prefix")
        Text("$prefix says $n")
    }
}

class WrappedSayer(c: Contextual) : Contextual by c

// A value class's: static methods that call the delegate's on the value,
// and the instance methods that call those.
@JvmInline
value class ValueOutline(val s: Outline) : Outline by s

@JvmInline
value class ValueMarks(val m: Marks) : Marks by m

// The library's interface, whose composable has default values.
class StyledBy(s: Styled) : Styled by s {
    @Composable
    override fun String.decorated(times: Int): String = repeat(times + 1)
}

@Composable
fun Delegation(n: Int) {
    val w = WrappedOutline(Plate(n))
    w.Draw("w")
    OpenWrappedOutline(Plate(2)).Draw("o")
    Text("area ${w.area} ${OpenWrappedOutline(Plate(n)).area}")
    Text("sum ${w.Sum(1, 2, n)}")
    val styled = StyledBy(BaseStyled())
    styled.Chip("chip")
    with(styled) { Text("ab".decorated()) }
    with(WrappedMarks(Marker("wm"))) {
        "a".Mark(n)
        Text("b".marked)
    }
    with(OpenWrappedMarks(Marker("om"))) { "c".Mark(n) }
    val v = ValueOutline(Plate(3))
    v.Draw("v")
    Text("value area ${v.area} sum ${v.Sum(n)}")
    with(ValueMarks(Marker("vm"))) {
        "d".Mark(n)
        Text("e".marked)
    }
    with("ctx") { WrappedSayer(Sayer()).Say(n) }
}

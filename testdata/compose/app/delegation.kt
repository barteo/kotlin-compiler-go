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
}

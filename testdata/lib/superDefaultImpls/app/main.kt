// An interface with JVM default methods inherits the library's bodies,
// and has no default methods for them: super calls through it call the
// library's DefaultImpls class's, as kotlinc's.
import lib.Format
import lib.Scale
import lib.Shape

interface Fancy : Shape {
    fun twice() {
        show(1)
        show(2)
    }

    override val name: String
        get() = "fancy " + super.name
}

class Loud : Fancy {
    override val name = "loud"

    override fun show(n: Int) {
        println("loud!")
        super.show(n)
    }
}

class Quiet : Fancy {
    override val name: String
        get() = super.name + "?"
}

class Px : Format {
    override fun format(n: Int, unit: String) = "$n$unit"
}

class Triple : Scale {
    override fun scale(n: Int, by: Int) = n * by * 3
}

fun main() {
    Loud().twice()
    Quiet().twice()
    val f: Format = Px()
    println(f.format() + " " + f.format(1) + " " + f.format(unit = "em"))
    val s: Scale = Triple()
    println(s.scale(1) + s.scale(1, 1))
    println(s.describe())
}

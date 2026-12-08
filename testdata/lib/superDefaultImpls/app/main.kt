// An interface with JVM default methods inherits the library's bodies,
// and has no default methods for them: super calls through it call the
// library's DefaultImpls class's, as kotlinc's.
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

fun main() {
    Loud().twice()
    Quiet().twice()
}

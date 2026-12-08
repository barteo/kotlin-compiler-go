// An interface's name called as a function: its companion's invoke
// operator, as an interface has no constructor.
interface Shape {
    fun area(): Int

    companion object {
        operator fun invoke(side: Int): Shape = object : Shape {
            override fun area() = side * side
        }
    }
}

class Outer {
    interface Greeter {
        companion object {
            operator fun invoke(): String = "hello"
        }
    }

    fun greet() = Greeter()
}

fun main() {
    println(Shape(3).area())
    println(Outer().greet())
    println(Outer.Greeter())
}

// kotlinc: -jvm-default=disable
// An interface compiled without JVM default methods, whose bodies are only
// in its DefaultImpls class.
package lib

interface Shape {
    val name: String
        get() = "shape"

    fun show(n: Int) {
        println("$name $n")
    }
}

// Abstract members with default values: their name$default methods are in
// DefaultImpls too, also of an interface without bodies, where callers
// compiled by either compiler look for them.
interface Format {
    fun format(n: Int = 7, unit: String = "px"): String
}

interface Scale {
    fun scale(n: Int, by: Int = 2): Int
    fun describe(): String = "scale " + scale(3)
}

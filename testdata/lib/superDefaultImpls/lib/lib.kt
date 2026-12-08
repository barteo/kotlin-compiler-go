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

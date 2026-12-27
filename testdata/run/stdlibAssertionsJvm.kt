// kotlinc: -Xassertions=jvm
// The classes whose assertions read a $assertionsDisabled field with
// -Xassertions=jvm, which their static initializers set: a suspend
// lambda's, an interface's DefaultImpls and those that copy an inline
// function's. The JVM runs without -ea, so the assertions are disabled.
import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.startCoroutine

inline fun checked(x: Int): Int {
    assert(x > 0) { "not positive: $x" }
    return x * 2
}

interface Shape {
    fun area(x: Int): Int {
        assert(x > 0)
        return x * x
    }
}

class Square : Shape

class Copier {
    fun twice(x: Int) = checked(x)
}

object Single {
    fun twice(x: Int) = checked(x)
}

fun run(block: suspend () -> Int) {
    block.startCoroutine(Continuation(EmptyCoroutineContext) { println("result ${it.getOrThrow()}") })
}

fun main() {
    println(Copier().twice(-3))
    println(Single.twice(4))
    println(Square().area(-2))
    run {
        assert(false) { "in a suspend lambda" }
        7
    }
    val fields = listOf("Copier", "Single", "Shape\$DefaultImpls").map { name ->
        name + " " + Class.forName(name).declaredFields.any { it.name == "\$assertionsDisabled" }
    }
    println(fields)
}

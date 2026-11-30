// References without a receiver to a function of an object in scope:
// a companion's, an enclosing object's, a superclass's companion's.

class Test {
    fun use(): List<Any> {
        val a: Any = ::companionPrivate
        val b: Any = ::companionPublic
        val c: () -> String = ::companionPublic
        return listOf(a, b, c, ::companionPrivate)
    }
    companion object {
        private fun companionPrivate() = "private"
        fun companionPublic() = "public"
    }
}

object Outer {
    fun f() = "outer"
    class Nested {
        fun g(): Any = ::f
    }
}

open class Base {
    companion object {
        fun inherited() = "inherited"
    }
}

class Derived : Base() {
    fun h(): Any = ::inherited
}

@Suppress("UNCHECKED_CAST")
fun call(x: Any) = (x as () -> String)()

fun main() {
    println(Test().use().map(::call))
    println(call(Outer.Nested().g()))
    println(call(Derived().h()))
}

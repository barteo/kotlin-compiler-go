// Properties of type Nothing, whose fields are java.lang.Void: their
// getters and the outer class's accessor of a companion's field return
// the field's value, a reference. kc returned with RETURN, which the
// verifier rejects (kotlinc's box test throwingInitializersCompanionObjects).

class C {
    companion object {
        val never: Nothing = run { throw IllegalStateException("C.never") }
    }
}

open class Parent {
    companion object {
        val never: Nothing = run { throw IllegalStateException("Parent.never") }
    }
}

class Child : Parent() {
    companion object {
        val normal = 42
    }
}

object O {
    val never: Nothing = run { throw IllegalStateException("O.never") }
}

class P {
    companion object {
        private val hidden: Nothing = run { throw IllegalStateException("P.hidden") }
    }

    fun read(): Nothing = hidden
}

fun attempt(name: String, f: () -> Any?) {
    try {
        f()
        println("$name: no exception")
    } catch (e: ExceptionInInitializerError) {
        println("$name: ${e::class.simpleName} ${e.cause?.message}")
    } catch (e: NoClassDefFoundError) {
        println("$name: ${e::class.simpleName} ${e.message}")
    }
}

fun main() {
    attempt("C") { C() }
    attempt("C again") { C() }
    attempt("C.never") { C.never }
    attempt("Child") { Child() }
    attempt("Parent") { Parent() }
    attempt("O.never") { O.never }
    attempt("P") { P().read() }
    attempt("topNever") { topNever }
}

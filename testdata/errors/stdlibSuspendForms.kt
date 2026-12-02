// suspend { } is a lambda with the suspend modifier (Kotlin 2.3's
// ParseLambdaWithSuspendModifier): kotlin.suspend can't be called in
// another form, and another function named suspend can't be called in
// that form, x.suspend { } or x suspend { }, as kotlinc's
// FirSuspendCallChecker.

@Target(AnnotationTarget.EXPRESSION)
@Retention(AnnotationRetention.SOURCE)
annotation class Ann

class A {
    infix fun <R> suspend(block: suspend () -> R): suspend () -> R = block
}

fun builtIn() {
    suspend { println() }
    @Ann suspend { println() }
    suspend @Ann l@{ return@l }
    kotlin.suspend { } // ERROR can only be called in the form of a modifier of a lambda
    suspend() { } // ERROR can only be called in the form of a modifier of a lambda
    suspend({ }) // ERROR can only be called in the form of a modifier of a lambda
    suspend<Unit> { } // ERROR can only be called in the form of a modifier of a lambda
    val w: (suspend () -> Int) -> Any? = ::suspend // ERROR can only be called in the form of a modifier of a lambda
}

fun nonBuiltIn() {
    A().suspend { println() } // ERROR calls in the form of 'suspend {}' are deprecated
    A() suspend { println() } // ERROR calls in the form of 'suspend {}' are deprecated
    A().suspend() { println() }
    A().suspend({ println() })
    A() suspend ({ println() })
    A().suspend<Unit> { println() }
    with(A()) {
        suspend { println() } // the modifier, not A's suspend
    }
}

class B {
    infix fun Int.suspend(c: () -> Unit) { c() }

    fun f() {
        1 suspend fun() { } // ERROR calls in the form of 'suspend fun' are deprecated
        1 suspend (fun() { })
    }
}

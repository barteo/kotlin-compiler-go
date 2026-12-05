// A lambda that a builder's lambda returns before its end, whose
// parameter's type nothing infers: K2 completes it as it returns it, and
// the parameter's members are unresolved.

class Container<A> {
    fun consume(arg: A) {}
}

fun <B> build(func: (Container<B>) -> B) {}

fun main(b: Boolean) {
    build { container ->
        if (b) {
            return@build { arg -> // ERROR cannot infer
                arg.length // ERROR unresolved reference: length
            }
        }
        container.consume({ arg: String -> })
    }
}

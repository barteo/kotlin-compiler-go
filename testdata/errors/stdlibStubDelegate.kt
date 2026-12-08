// A local delegated to a builder's variable not inferred yet, through a
// generic extension getValue or provideDelegate of its own type
// parameter: as K2, the operator's type parameter can't be inferred, and
// the local has the variable's type, a stub receiver.
fun <R> a(lambda: List<R>.(R) -> Unit) {}

fun <T> T.extension() {}

class Box<TIn>(val t: TIn)

fun getValue() {
    operator fun <T> T.getValue(thisRef: Any?, prop: Any?): T = this
    a { // ERROR cannot infer type for type parameter 'R'
        val v by this.get(0) // ERROR cannot infer type for type parameter 'T'
        v.extension() // ERROR the type of a receiver hasn't been inferred yet
    }
}

fun provideDelegate() {
    operator fun <T> T.provideDelegate(thisRef: Any?, prop: Any?): Box<T> = Box(this)
    operator fun <T> Box<T>.getValue(thisRef: Any?, prop: Any?): T = this.t
    a { // ERROR cannot infer type for type parameter 'R'
        val v by this.get(0) // ERROR cannot infer type for type parameter 'T'
        v.extension() // ERROR the type of a receiver hasn't been inferred yet
    }
}

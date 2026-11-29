// Context arguments from enclosing objects and companions, which are
// implicit receivers in nested classes too, past the class's own this,
// and only those that fit the type parameter's bound: in a class nested
// in object O : Foo, test() for <T : Foo> is test(O), not the nested
// class's this, which isn't a Foo. The supertype list of a class nested in
// O, where the class's this isn't available, takes O too.
interface Foo

context(t: T)
fun <T : Foo> test() = t

val functional: context(String, Foo) () -> Foo = { contextOf<Foo>() }
val single: context(Foo) () -> Foo = { contextOf<Foo>() }

open class Base(val f: Foo)

object O : Foo {
    override fun toString() = "O"

    class FooImpl : Base(test()), Foo {
        override fun toString() = "FooImpl"

        class Bar {
            fun bar(): String {
                val o: O = test()
                return o.toString()
            }
            fun viaFunctionType() = with("") { functional() }
            fun viaSingle() = single()
        }

        fun own() = test() // its own this, nearer than O
    }
}

class K {
    companion object : Foo {
        override fun toString() = "K.Companion"
    }

    class N {
        fun get() = test()
    }
}

fun main() {
    println(O.FooImpl.Bar().bar())
    println(O.FooImpl().f)
    println(O.FooImpl.Bar().viaFunctionType())
    println(O.FooImpl.Bar().viaSingle())
    println(O.FooImpl().own())
    println(K.N().get())
}

// A property of a type parameter's type that a subclass's supertype makes
// a function type, invoked on an implicit receiver: value(1) in
// with(Fn()) { } for G's val value: T, of a Fn : G<(Int) -> String>.
open class G<T>(val value: T)

class Fn : G<(Int) -> String>({ "fn $it" })

class Ext : G<String.(Int) -> Int>({ length + it }) {
    fun own() = "abc".value(1)
}

class Gen<U>(v: U.(Int) -> Int) : G<U.(Int) -> Int>(v) {
    fun of(u: U) = u.value(2)
}

fun main() {
    with(Fn()) { println(value(1)) }
    println(Fn().run { value(2) })
    Fn().apply { println(value(3)) }
    with(Ext()) { println("ab".value(4)) }
    println(Fn().value(5))
    println(Ext().own())
    println(Gen<String> { length * it }.of("xyz"))
}

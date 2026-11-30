// Type arguments of p<A>() go to p's invoke, unless p has type parameters
// of its own: then K2 takes them for neither. A generic property's type
// parameters are inferred from its context arguments too.

interface Context<A>
class ContextImpl<A> : Context<A>
class Receiver<A>

val <A> Receiver<A>.hello1: String get() = "hello 1"

context(_: Context<A>)
val <A> hello2: String get() = "hello 2"

context(_: Context<B>)
val <A, B> Receiver<A>.hello3: String get() = "hello 3"

operator fun <A, B> String.invoke(): String = "world"

class GBox { operator fun <T> invoke(): T? = null }

fun f(receiver: Receiver<Int>, g: GBox) {
    receiver.hello1<Int, String>() // ERROR type arguments are not allowed on implicit invoke call
    with(ContextImpl<String>()) {
        hello2<String, Int>() // ERROR type arguments are not allowed on implicit invoke call
        receiver.hello3
        receiver.hello3<Int, String>() // ERROR type arguments are not allowed on implicit invoke call
        Unit
    }
    val s = "a"
    s<Int, Int>()
    val n: Int? = g<Int>()
}

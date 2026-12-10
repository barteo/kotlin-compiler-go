// A variable bounded by a self type (E : Enum<E>) is fixed first, to its
// captured star, which then gives the variables nothing else constrains.
interface Src<T>
interface Sink<T>

class S<T>(val name: String) : Src<T>
class K<T>(val name: String) : Sink<T>

fun <E1> createSrc(): Src<E1> = S("src")
fun <E2 : Enum<E2>> defaultSink(): Sink<E2> = K("sink")

fun <R> connect(a: Src<R>, b: Sink<R>): String = (a as S<R>).name + "->" + (b as K<R>).name

enum class Color { RED }

fun main() {
    println(connect(createSrc(), defaultSink()))
    println(connect<Color>(createSrc(), defaultSink()))
}

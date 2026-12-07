// Overloads that differ in their context parameters, which K2 resolves
// without ambiguity: a non-generic one over a generic one, a generic one
// whose bounds the context argument doesn't meet left out, and one whose
// context isn't found left out. Functions and properties alike.

interface Box<T>
class StrBox : Box<String>
class IntBox : Box<Int>
interface Ca
interface Cb
class CaBox : Box<Ca>

context(_: Box<String>)
fun pick(s: String) = "non-generic $s"
context(_: Box<T>)
fun <T> pick(t: T) = "generic $t"

context(_: Box<String>)
val picked get() = "non-generic property"
context(_: Box<T>)
@get:JvmName("pickedGeneric")
val <T> picked get() = "generic property"

context(_: Box<T>)
fun <T> bounded() = "any T"
context(_: Box<T>)
@JvmName("boundedCb")
fun <T : Cb> bounded() = "T : Cb"

context(_: Box<T>)
val <T> boundedp get() = "any T property"
context(_: Box<T>)
@get:JvmName("boundedpCb")
val <T : Cb> boundedp get() = "T : Cb property"

fun plain() = "no context"
context(_: Box<T>)
fun <T> plain(n: Int = 0) = "generic with default"

context(b: Box<String>)
fun strings() {
    println(pick("a"))
    println(picked)
}

context(b: Box<Int>)
fun ints() {
    println(pick(1))
    println(picked)
}

context(b: Box<Ca>)
fun cas() {
    println(bounded())
    println(boundedp)
    println(plain())
}

fun main() {
    with(StrBox()) { strings() }
    with(IntBox()) { ints() }
    with(CaBox()) { cas() }
}

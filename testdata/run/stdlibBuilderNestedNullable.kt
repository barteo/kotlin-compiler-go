// Nested builders whose variables a call relates as V = T?: R1 of the
// outer builder is E? of select2 in the inner one, whose E takes the inner
// builder's Int and the outer's String. Both builders' variables are
// solved in one system, as K2 does: E is Comparable<*> & Serializable,
// and R1 its nullable.
class Inv<K>(val v: K)

class Builder<R> {
    val items = mutableListOf<R>()
    fun emit(r: R) { items += r }
    fun get(): R = items.first()
    fun getInv(): Inv<R> = Inv(get())
}

fun <R1> build(block: Builder<R1>.() -> Unit): List<R1> = Builder<R1>().apply(block).items
fun <R2> build2(block: Builder<R2>.() -> Unit): List<R2> = Builder<R2>().apply(block).items

fun <E> select2(x: E, y: Inv<E?>): E = x
fun <E> select3(x: E?, y: Inv<E?>): E = x!!

fun main() {
    val a = build {
        emit(if (true) "1" else null)
        println(build2 {
            emit(1)
            println(select2(get(), this@build.getInv()))
        })
    }
    println(a)
    val b = build {
        emit("2")
        println(build2 {
            emit(2)
            println(select3(this@build.get(), getInv()))
        })
    }
    println(b)
}

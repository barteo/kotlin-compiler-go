// A statement drops the value of a suspend call as the Object it is, also a safe call's or a type parameter's.
import kotlin.coroutines.*
import kotlin.coroutines.intrinsics.*

val queue = ArrayDeque<() -> Unit>()

suspend fun <T> later(x: T): T = suspendCoroutineUninterceptedOrReturn { c ->
    queue.addLast { c.resume(x) }
    COROUTINE_SUSPENDED
}

interface Store {
    suspend fun has(a: String): Boolean
    suspend fun size(a: String): Long
    suspend fun name(a: String): String
    suspend fun touch(a: String)
    suspend fun <T> same(x: T): T
}

class Slow : Store {
    override suspend fun has(a: String): Boolean = later(a == "a")
    override suspend fun size(a: String): Long = later(4L)
    override suspend fun name(a: String): String = later(a)
    override suspend fun touch(a: String) {
        later(1)
        println("touch $a")
    }
    override suspend fun <T> same(x: T): T = later(x)
}

class Uses(val store: Store?) {
    suspend fun inTry(a: String) {
        try {
            store?.has(a)
        } catch (e: IllegalStateException) {
            println("no")
        }
    }

    suspend fun safe(a: String) {
        store?.has(a)
        store?.size(a)
        store?.name(a)
        store?.touch(a)
        store?.same(3L)
        store?.same("x")
        store?.same(7)
    }

    suspend fun direct(a: String) {
        val s = store ?: return
        s.size(a)
        s.same(5L)
        s.same(2.5)
        s.same('c')
        s.same("s")
        s.has(a)
    }

    suspend fun branches(a: String, x: Long): Long {
        val q = 10L + (store?.size(a) ?: 1L)
        if (x > 2) store?.size(a) else store?.has(a)
        when (x) {
            1L -> store?.same(x)
            else -> store?.size(a)
        }
        return q
    }
}

fun run(f: suspend () -> Unit) {
    f.startCoroutine(Continuation(EmptyCoroutineContext) { println(it) })
    while (queue.isNotEmpty()) queue.removeFirst()()
}

fun main() {
    for (u in listOf(Uses(Slow()), Uses(null))) run {
        u.inTry("a")
        u.safe("b")
        u.direct("c")
        println(u.branches("d", 1))
        println(u.branches("e", 3))
    }
}

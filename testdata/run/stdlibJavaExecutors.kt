// A fixed thread pool runs its tasks, then shuts down and terminates
// with no thread left; one call site dispatches over many receiver
// classes, from one thread and from several; instanceof follows
// interfaces inherited through classes and other interfaces.

import java.util.concurrent.Callable
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

interface Shape {
    fun weight(): Int
}

interface Named : Shape
interface Tagged : Named

abstract class Base : Tagged

class S0 : Shape { override fun weight() = 0 }
class S1 : Shape { override fun weight() = 1 }
class S2 : Named { override fun weight() = 2 }
class S3 : Named { override fun weight() = 3 }
class S4 : Base() { override fun weight() = 4 }
class S5 : Base() { override fun weight() = 5 }
class S6 : Tagged { override fun weight() = 6 }
open class S7 : Shape { override fun weight() = 7 }
class S8 : S7() { override fun weight() = 8 }
class S9 : S7()
class S10 : Base() { override fun weight() = 10 }
class S11 : Shape { override fun weight() = 11 }

fun shapes(): List<Shape> = listOf(S0(), S1(), S2(), S3(), S4(), S5(), S6(), S7(), S8(), S9(), S10(), S11())

// total is one call site that sees every class.
fun total(xs: List<Shape>, rounds: Int): Long {
    var s = 0L
    for (r in 0 until rounds) {
        for (x in xs) {
            s += x.weight()
        }
    }
    return s
}

fun pool() {
    val p = Executors.newFixedThreadPool(4) as ThreadPoolExecutor
    val done = AtomicInteger()
    val futures = (1..20).map { i -> p.submit(Callable { done.incrementAndGet(); i * i }) }
    println("sum " + futures.sumOf { it.get() })
    println("done " + done.get())
    println("largest " + p.largestPoolSize)
    p.shutdown()
    println("terminated " + p.awaitTermination(10, TimeUnit.SECONDS))
    println("isTerminated " + p.isTerminated + " poolSize " + p.poolSize)
    println("completed " + p.completedTaskCount)
}

fun parallelDispatch() {
    val xs = shapes()
    val p = Executors.newFixedThreadPool(4)
    val start = CountDownLatch(1)
    val futures = (0 until 4).map { k ->
        p.submit(Callable {
            start.await()
            total(xs.drop(k) + xs.take(k), 2000)
        })
    }
    start.countDown()
    println("parallel " + futures.map { it.get() })
    p.shutdown()
    println("parallel terminated " + p.awaitTermination(10, TimeUnit.SECONDS))
}

fun main() {
    pool()
    val xs = shapes()
    println("total " + total(xs, 1000))
    println("total reversed " + total(xs.reversed(), 1000))
    parallelDispatch()
    for (x in xs) {
        val kinds = listOf(x is Shape, x is Named, x is Tagged, x is Base, x is S7)
        println(x.javaClass.simpleName + " " + kinds.joinToString(" ") { if (it) "1" else "0" })
    }
    val any: Any = S5()
    println("Runnable " + (any is Runnable) + " Tagged " + (any is Tagged))
}

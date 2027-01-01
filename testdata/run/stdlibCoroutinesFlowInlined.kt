// Crossinline suspend lambdas that kotlinx.coroutines' inline Flow
// operators keep in objects of their own (map's Flow and collector,
// collectIndexed's FlowCollector) are inlined into copies of those
// classes, as kotlinc's: the lambdas' captures and the caller's this go to
// fields of the copies, their suspension points are the copies' state
// machines', and their returns leave only the lambda. A reference passed
// for one is inlined the same way, a suspend function's too.
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*

fun double(x: Int) = x * 2

suspend fun slowTriple(x: Int): Int {
    yield()
    return x * 3
}

class Scaler(val k: Int) {
    fun scaled(f: Flow<Int>): Flow<Int> = f.map { it * k }.filter { it % 2 == 0 }

    suspend fun labels(f: Flow<Int>): List<String> =
        f.mapNotNull { if (it > k) "big $it" else null }.toList()
}

suspend fun lastProduct(f: Flow<Int>): Int {
    var last = 0
    f.collectIndexed { i, v ->
        delay(1)
        last = i * v
    }
    return last
}

suspend fun chain(f: Flow<Int>, offset: Int): List<Int> {
    val seen = mutableListOf<Int>()
    return f.onEach { seen += it }
        .map {
            if (it == 2) return@map -1
            delay(1)
            it + offset
        }
        .filter { it != 0 }
        .toList() + seen
}

fun main() = runBlocking {
    val f = flowOf(1, 2, 3, 4)
    println(Scaler(3).scaled(f).toList())
    println(Scaler(2).labels(f))
    println(lastProduct(flowOf(5, 6, 7)))
    println(chain(f, 10))
    println(f.map(::double).toList())
    println(f.map(::slowTriple).toList())
    println(f.map(Int::inc).filter { it > 2 }.toList())
    var calls = 0
    println(f.map { calls++; it.toString() }.onEach { delay(1) }.toList() + calls)
}

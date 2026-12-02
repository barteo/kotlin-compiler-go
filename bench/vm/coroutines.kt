// kotlinx.coroutines: a channel ping-pong between two coroutines, and
// many coroutines that yield, under runBlocking.
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield

fun main() {
    val start = System.nanoTime()
    var total = 0L
    runBlocking {
        val ping = Channel<Int>()
        val pong = Channel<Int>()
        launch {
            for (x in ping) pong.send(x + 1)
            pong.close()
        }
        launch {
            for (i in 0 until 50_000) ping.send(i)
            ping.close()
        }
        for (y in pong) total += y
        var steps = 0
        repeat(1000) {
            launch {
                repeat(20) {
                    steps++
                    yield()
                }
            }
        }
        launch { }.join()
        while (steps < 20_000) yield()
        total += steps
    }
    val ns = System.nanoTime() - start
    println(total)
    System.err.println("bench-ns $ns")
}

// System.exit from one thread ends threads spinning in loops of each
// shape: tested at the bottom, as do-while and for-in-range loops are,
// and over a Long compared with an Int.

fun doWhile(): Long {
    var i = 0
    var s = 0L
    do {
        s += i
        i++
    } while (i != -1 || s != 1L)
    return s
}

fun forInRange(): Long {
    var s = 0L
    while (s != 1L) {
        for (i in 0..2147483647) {
            s += i
        }
    }
    return s
}

fun longLoop(): Long {
    var j = 0L
    var s = 0L
    val n = 2147483647
    while (j < n || s != 1L) {
        s += j
        j++
    }
    return s
}

fun main() {
    Thread(Runnable { doWhile() }).start()
    Thread(Runnable { forInRange() }).start()
    Thread(Runnable { longLoop() }).start()
    Thread(Runnable {
        Thread.sleep(200)
        println("exiting")
        System.exit(0)
    }).start()
    println("spinning")
    doWhile()
}

// The standard library's inline functions with default values, copied
// from their name$default bodies: as kotlinc's inliner, the copy folds
// the tests of the masks of the omitted arguments, which it doesn't
// store, nor the marker, and leaves out the default values of the passed
// arguments (see TestInlineDefaults).
import java.io.ByteArrayInputStream
import java.io.File
import java.nio.charset.Charset
import kotlin.coroutines.Continuation
import kotlin.coroutines.EmptyCoroutineContext
import kotlin.coroutines.resume
import kotlin.coroutines.startCoroutine
import kotlin.coroutines.suspendCoroutine

fun omitted(s: String): ByteArray = s.toByteArray()

fun passed(s: String): ByteArray = s.toByteArray(Charsets.ISO_8859_1)

var calls = 0

fun latin(): Charset {
    calls++
    return Charsets.ISO_8859_1
}

fun passedCall(s: String): ByteArray = s.toByteArray(latin())

fun firstOmitted(f: File): String = f.bufferedReader(bufferSize = 16).use { it.readLine() }

fun size(): Int {
    calls++
    return 32
}

// The placeholder of the omitted charset is under a call's result, which
// the copy can't take back: the copy stores it, then the default value.
fun firstOmittedCall(f: File): String = f.bufferedReader(bufferSize = size()).use { it.readLine() }

fun allOmitted(bytes: ByteArray): String = ByteArrayInputStream(bytes).reader().readText()

fun decode(bytes: ByteArray): String = bytes.toString(Charsets.UTF_8) + bytes.toString()

fun file(f: File): String {
    f.writeText("line one\nline two\n")
    return f.bufferedReader().use { it.readLine() } + "|" + f.reader(Charsets.UTF_8).use { it.readText().length }
}

fun nullable(s: String?): Int = s?.toByteArray()?.size ?: -1

suspend fun pause(): Int = suspendCoroutine { it.resume(1) }

// A copy in a suspend function's state machine, around suspension points.
suspend fun suspending(s: String): Int {
    val a = s.toByteArray()
    val p = pause()
    val b = ByteArrayInputStream(a).bufferedReader().readLine()
    return p + pause() + b.length
}

fun main() {
    println(omitted("héllo").size)
    println(passed("héllo").size)
    println(passedCall("héllo").size)
    println(allOmitted("all".toByteArray()))
    println(decode("dé".toByteArray()).length)
    val f = File.createTempFile("kcdefaults", ".txt")
    try {
        println(file(f))
        println(firstOmitted(f))
        println(firstOmittedCall(f))
    } finally {
        f.delete()
    }
    println(nullable(null))
    println(nullable("ab"))
    println(calls)
    var result = 0
    suspend { suspending("xyz") }.startCoroutine(Continuation(EmptyCoroutineContext) { result = it.getOrThrow() })
    println(result)
}

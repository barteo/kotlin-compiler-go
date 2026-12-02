// Runtime API that IntelliJ's core and detekt reach under kc run: system
// properties, doPrivileged, the atomic field updaters' final methods,
// the shared empty collections, windows-125x charsets, property change
// events, URL.toURI, Path.relativize with "." and "..", ReferenceQueue
// timeouts and shutdown hooks.
import java.beans.PropertyChangeEvent
import java.beans.PropertyChangeListener
import java.beans.PropertyChangeSupport
import java.io.ByteArrayInputStream
import java.io.File
import java.io.IOException
import java.io.InputStreamReader
import java.lang.ref.ReferenceQueue
import java.nio.file.Paths
import java.security.AccessController
import java.security.PrivilegedAction
import java.security.PrivilegedActionException
import java.security.PrivilegedExceptionAction
import java.util.Collections
import java.util.EventObject
import java.util.concurrent.atomic.AtomicIntegerFieldUpdater
import java.util.concurrent.atomic.AtomicReferenceFieldUpdater

class Counter {
    @Volatile @JvmField var n = 0
    @Volatile @JvmField var s: String = "a"
}

class Bean {
    val pcs = PropertyChangeSupport(this)
    override fun toString() = "Bean"
}

fun attempt(what: String, f: () -> Any?) {
    try {
        println("$what: ${f()}")
    } catch (e: Exception) {
        println("$what: ${e.javaClass.name}: ${e.message}")
    }
}

fun properties() {
    System.setProperty("kc.test.flag", "TRUE")
    println(java.lang.Boolean.getBoolean("kc.test.flag"))
    println(java.lang.Boolean.getBoolean("kc.test.missing"))
    println(System.getProperties().getProperty("kc.test.flag"))
    println(System.clearProperty("kc.test.flag"))
    println(System.getProperty("kc.test.flag"))
    println(File(System.getProperty("user.dir")).isAbsolute)
    println(System.getProperty("user.dir") == File("").absolutePath)
    println(System.getProperty("os.name").isNotEmpty() && System.getProperty("os.version").isNotEmpty())
    try {
        System.getenv().put("A", "B")
    } catch (e: UnsupportedOperationException) {
        println("getenv is unmodifiable")
    }
}

@Suppress("DEPRECATION", "removal")
fun privileged() {
    println(AccessController.doPrivileged(PrivilegedAction { "action" }))
    println(AccessController.doPrivileged(PrivilegedExceptionAction { "exception action" }))
    try {
        AccessController.doPrivileged(PrivilegedExceptionAction<String> { throw IOException("boom") })
    } catch (e: PrivilegedActionException) {
        println("wrapped ${e.exception}")
    }
    try {
        AccessController.doPrivileged(PrivilegedExceptionAction<String> { throw IllegalStateException("rt") })
    } catch (e: IllegalStateException) {
        println("unwrapped ${e.message}")
    }
}

fun updaters() {
    val c = Counter()
    val iu = AtomicIntegerFieldUpdater.newUpdater(Counter::class.java, "n")
    println(iu.updateAndGet(c) { it + 5 })
    println(iu.getAndUpdate(c) { it * 2 })
    println(iu.accumulateAndGet(c, 3) { a, b -> a + b })
    println(c.n)
    val ru = AtomicReferenceFieldUpdater.newUpdater(Counter::class.java, String::class.java, "s")
    println(ru.updateAndGet(c) { it + "b" })
    println(ru.getAndUpdate(c) { it.uppercase() })
    println(ru.accumulateAndGet(c, "!") { a, b -> a + b })
    println(c.s)
    val ai = java.util.concurrent.atomic.AtomicInteger(1)
    println(ai.updateAndGet { it * 10 })
    val aa = java.util.concurrent.atomic.AtomicIntegerArray(2)
    println(aa.accumulateAndGet(1, 7) { a, b -> a + b })
}

fun empties() {
    println(Collections.emptyList<String>() === Collections.emptyList<Int>())
    println(Collections.emptySet<String>() === Collections.emptySet<Int>())
    println(Collections.emptyMap<String, String>() === Collections.emptyMap<Int, Int>())
    println(Collections.EMPTY_LIST === Collections.emptyList<Any>())
    println(Collections.EMPTY_SET === Collections.emptySet<Any>())
    println(Collections.EMPTY_MAP === Collections.emptyMap<Any, Any>())
    println("${Collections.emptyList<String>()} ${Collections.emptySet<String>()} ${Collections.emptyMap<String, String>()}")
    attempt("add") { Collections.emptyList<String>().add("x") }
}

fun charsets() {
    val cp = charset("windows-1251")
    println(cp.name() + " " + java.nio.charset.Charset.isSupported("cp1251") + " " + charset("CP1251").name())
    val bytes = "Привет, мир — €№".toByteArray(cp)
    println(bytes.joinToString(" ") { (it.toInt() and 0xff).toString(16) })
    println(String(bytes, cp))
    println("日".toByteArray(cp).toList())
    println(String(byteArrayOf(0x98.toByte(), 0x41), cp).map { it.code })
    println(cp.newEncoder().canEncode('Я').toString() + " " + cp.newEncoder().canEncode('日'))
    println(InputStreamReader(ByteArrayInputStream(bytes), cp).encoding)
    val w = charset("windows-1252")
    println(String(byteArrayOf(0x80.toByte(), 0x9f.toByte(), 0xe9.toByte()), w) + " " + "Œé".toByteArray(w).toList())
    println(cp.contains(charset("US-ASCII")).toString() + " " + cp.contains(w))
}

fun events() {
    val b = Bean()
    val all = PropertyChangeListener { e -> println("all ${e.propertyName} ${e.oldValue} -> ${e.newValue} from ${e.source}") }
    b.pcs.addPropertyChangeListener(all)
    b.pcs.addPropertyChangeListener("size", PropertyChangeListener { e -> println("size ${e.newValue}") })
    b.pcs.firePropertyChange("size", 1, 2)
    b.pcs.firePropertyChange("size", 2, 2)
    b.pcs.firePropertyChange("name", null, "x")
    b.pcs.firePropertyChange("flag", false, true)
    b.pcs.firePropertyChange("flag", true, true)
    b.pcs.firePropertyChange("o", "same", "same")
    b.pcs.firePropertyChange(PropertyChangeEvent(b, "direct", null, null))
    println("${b.pcs.hasListeners("size")} ${b.pcs.hasListeners("name")} ${b.pcs.getPropertyChangeListeners("size").size}")
    b.pcs.removePropertyChangeListener(all)
    b.pcs.firePropertyChange("name", "x", "y")
    println(b.pcs.hasListeners("name"))
    val e = PropertyChangeEvent(b, "p", 1, 2)
    e.propagationId = "id"
    println(e)
    println(EventObject("src"))
    attempt("null source") { EventObject(null) }
}

fun relativize() {
    for ((a, b) in listOf(
        "/a/." to "/a/jvm/x", "/a/./b" to "/a/c", "/a" to "/a/./jvm", "/a/.." to "/b", "a/." to "a/b",
        "." to "jvm", "" to "a", "a" to "a/../b", "/a/b/.." to "/a/c", "a/./b" to "a/b/c",
        ".." to "a", "a/.." to "b", "/a/b" to "/a/b/.", "x/../.." to "y",
    )) {
        attempt("$a | $b") { Paths.get(a).relativize(Paths.get(b)) }
    }
}

fun main() {
    properties()
    privileged()
    updaters()
    empties()
    charsets()
    events()
    relativize()
    attempt("toURI") { java.net.URL("https://github.com/JetBrains/kotlin/blob/v1.3.50/a.kt").toURI() }
    attempt("toURI space") { java.net.URL("http://h/a b").toURI() }
    println(ReferenceQueue<Any>().remove(1))
    attempt("remove(-1)") { ReferenceQueue<Any>().remove(-1) }
    val rt = Runtime.getRuntime()
    rt.addShutdownHook(Thread { println("hook ran") })
    val h = Thread { println("removed hook ran") }
    rt.addShutdownHook(h)
    println(rt.removeShutdownHook(h))
    println(rt.removeShutdownHook(h))
    attempt("twice") {
        val x = Thread {}
        rt.addShutdownHook(x)
        rt.addShutdownHook(x)
    }
    println("main done")
}

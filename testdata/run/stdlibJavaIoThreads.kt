import java.io.*
import java.lang.ref.PhantomReference
import java.lang.ref.ReferenceQueue
import java.util.Vector

class Upper(r: Reader) : FilterReader(r) {
    override fun read(): Int {
        val c = super.read()
        return if (c < 0) c else Character.toUpperCase(c)
    }
    override fun read(buf: CharArray, off: Int, len: Int): Int {
        val n = super.read(buf, off, len)
        for (i in off until off + maxOf(n, 0)) buf[i] = Character.toUpperCase(buf[i])
        return n
    }
}

class Stars(w: Writer) : FilterWriter(w) {
    override fun write(c: Int) { super.write(if (c == ' '.code) '*'.code else c) }
    override fun write(s: String, off: Int, len: Int) { for (i in off until off + len) write(s[i].code) }
}

class Closing(val name: String, data: String) : ByteArrayInputStream(data.toByteArray()) {
    override fun close() { println("close $name"); super.close() }
}

fun main() {
    val r = Upper(StringReader("hello, filter"))
    println(r.read().toChar())
    val buf = CharArray(20)
    val n = r.read(buf, 0, 20)
    println(String(buf, 0, n))
    println(r.markSupported())
    println(r.read())

    val sw = StringWriter()
    val w = Stars(sw)
    w.write("a b c")
    w.write(' '.code)
    w.write(charArrayOf('x', ' ', 'y'), 0, 3)
    w.flush()
    println(sw)

    val s = SequenceInputStream(Closing("one", "ab"), Closing("two", "cd"))
    val sb = StringBuilder()
    while (true) { val c = s.read(); if (c < 0) break; sb.append(c.toChar()) }
    println(sb)
    println(s.read())
    s.close()

    val v = Vector<InputStream>()
    v.add(Closing("x", "123")); v.add(Closing("y", "")); v.add(Closing("z", "45"))
    val s2 = SequenceInputStream(v.elements())
    val b = ByteArray(10)
    var k = s2.read(b, 0, 10)
    while (k >= 0) { println("read $k ${String(b, 0, k)}"); k = s2.read(b, 0, 10) }
    val v2 = Vector<InputStream>()
    v2.add(Closing("p", "pq")); v2.add(Closing("q", "rs"))
    val out = ByteArrayOutputStream()
    println(SequenceInputStream(v2.elements()).transferTo(out))
    println(out)
    try { SequenceInputStream(v.elements()).read(b, 5, 10) } catch (e: IndexOutOfBoundsException) { println(e.message) }

    println(InvalidClassException("Foo", "bad").message)
    println(InvalidClassException("just msg").message)
    println(InvalidClassException("C", "m").classname)
    println(InterruptedIOException("intr").message)
    println(StreamCorruptedException("sc").message)
    val iie = InterruptedIOException("x"); iie.bytesTransferred = 7; println(iie.bytesTransferred)

    val q = ReferenceQueue<Any>()
    val pr = PhantomReference(Any(), q)
    println(pr.get())

    val main = Thread.currentThread().threadGroup
    println(main)
    println(main.name + " " + main.parent.name + " " + main.parent.parent)
    val g = ThreadGroup("workers")
    println(g.parent === main)
    println(g.parentOf(g))
    println(main.parentOf(g))
    println(g.parentOf(main))
    g.maxPriority = 7
    println(g.maxPriority)
    val sub = ThreadGroup(g, "sub")
    println(sub.maxPriority)
    println(sub)
    val lock = Object()
    var ready = 0
    val t = Thread(g, {
        synchronized(lock) { ready = 1; (lock as Object).notifyAll(); while (ready == 1) (lock as Object).wait() }
    }, "w1")
    println(t.threadGroup.name)
    println(t.priority)
    t.start()
    synchronized(lock) { while (ready == 0) (lock as Object).wait() }
    println(g.activeCount())
    val arr = arrayOfNulls<Thread>(5)
    println(g.enumerate(arr))
    println(arr[0]?.name)
    val ga = arrayOfNulls<ThreadGroup>(5)
    println(main.enumerate(ga, false))
    println(ga[0]?.name)
    println(main.activeGroupCount())
    synchronized(lock) { ready = 2; (lock as Object).notifyAll() }
    t.join()
    println(t.threadGroup)
    println(g.activeCount())

    val eg = object : ThreadGroup("handled") {
        override fun uncaughtException(t: Thread, e: Throwable) { println("group caught ${e.message} in ${t.name}") }
    }
    val t2 = Thread(eg, { throw RuntimeException("boom") }, "w2")
    t2.start(); t2.join()
    val t3 = Thread(eg, "w3")
    println(t3.uncaughtExceptionHandler === eg)
    try { t3.stop() } catch (e: UnsupportedOperationException) { println("stop unsupported") }
}

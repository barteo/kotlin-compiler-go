import java.nio.*
import java.nio.charset.*
import java.util.Arrays

fun show(vararg xs: Any?) {
    val sb = StringBuilder("[")
    var first = true
    for (x in xs) {
        if (!first) sb.append(", ")
        sb.append(x)
        first = false
    }
    println(sb.append("]"))
}

fun attempt(name: String, f: () -> Any?) {
    try {
        show(name, f())
    } catch (e: Exception) {
        show(name, "threw", e.toString())
    }
}

fun bytes(vararg xs: Int): ByteArray {
    val b = ByteArray(xs.size)
    var i = 0
    while (i < xs.size) {
        b[i] = xs[i].toByte()
        i++
    }
    return b
}

fun rest(b: ByteBuffer): String {
    val d = b.duplicate()
    val out = ByteArray(d.remaining())
    d.get(out)
    return Arrays.toString(out)
}

fun main() {
    // Position, limit, flip, compact.
    val b = ByteBuffer.allocate(8)
    show(b, b.order(), b.hasArray(), b.isDirect, b.isReadOnly)
    b.put(1.toByte()).put(2.toByte()).put(3.toByte())
    show(b.position(), b.limit(), b.remaining(), b.hasRemaining())
    b.flip()
    show(b, b.get(), b.get(1), b.remaining())
    b.compact()
    show(b, Arrays.toString(b.array()))
    b.clear()
    b.position(2).mark()
    b.position(5)
    b.reset()
    show(b.position())
    attempt("reset without mark") { ByteBuffer.allocate(2).reset() }
    attempt("position > limit") { ByteBuffer.allocate(4).limit(3).position(5) }
    attempt("negative position") { ByteBuffer.allocate(4).position(-1) }
    attempt("limit > capacity") { ByteBuffer.allocate(4).limit(9) }
    attempt("allocate -1") { ByteBuffer.allocate(-1) }
    attempt("underflow") { (ByteBuffer.allocate(1).position(1) as ByteBuffer).get() }
    attempt("overflow") { ByteBuffer.allocate(1).put(1.toByte()).put(2.toByte()) }
    attempt("get index") { ByteBuffer.allocate(4).get(4) }
    attempt("bulk underflow") { ByteBuffer.allocate(2).get(ByteArray(3)) }
    attempt("wrap range") { ByteBuffer.wrap(ByteArray(4), 1, 9) }

    // Wrapping shares the array.
    val arr = bytes(10, 20, 30, 40, 50)
    val w = ByteBuffer.wrap(arr, 1, 3)
    show(w, w.arrayOffset(), w.get())
    arr[2] = 99
    show(w.get(), rest(w))
    val s = w.slice()
    show(s, s.arrayOffset(), s.get(0))
    s.put(0, 7)
    show(Arrays.toString(arr))
    val d = w.duplicate()
    d.position(1)
    show(w.position(), d.position(), s.capacity())
    show(ByteBuffer.wrap(arr).slice(1, 2), ByteBuffer.wrap(arr).slice(1, 2).get(1))

    // Read-only buffers.
    val ro = ByteBuffer.wrap(bytes(1, 2, 3)).asReadOnlyBuffer()
    show(ro, ro.isReadOnly, ro.hasArray(), ro.get(2))
    attempt("ro put") { ro.put(0, 1) }
    attempt("ro array") { ro.array() }

    // Byte order and multi-byte values.
    val m = ByteBuffer.allocate(16)
    m.putInt(0x01020304).putShort(0x0506).putChar('A')
    show(rest(m.duplicate().flip() as ByteBuffer))
    m.order(ByteOrder.LITTLE_ENDIAN)
    m.putInt(0, 0x01020304)
    show(rest(m.duplicate().flip() as ByteBuffer), m.order(), m.getInt(0), m.getShort(4))
    m.clear()
    m.order(ByteOrder.BIG_ENDIAN)
    m.putLong(0x0102030405060708L).putDouble(1.5)
    m.flip()
    show(java.lang.Long.toHexString(m.getLong()), m.getDouble(), m.remaining())
    m.clear()
    m.putFloat(2.25f)
    show(m.getFloat(0), m.getInt(0), m.get(0))
    attempt("getInt underflow") { ByteBuffer.allocate(3).getInt() }
    attempt("getLong index") { ByteBuffer.allocate(8).getLong(1) }
    show(ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).slice().order(), ByteOrder.nativeOrder())

    // Views.
    val vb = ByteBuffer.wrap(bytes(0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3))
    vb.position(4)
    val ib = vb.asIntBuffer()
    show(ib, ib.get(0), ib.get(1), ib.order(), ib.hasArray())
    ib.put(0, 258)
    show(rest(vb.duplicate().position(0) as ByteBuffer))
    val lib = vb.duplicate().order(ByteOrder.LITTLE_ENDIAN).asIntBuffer()
    show(lib.get(0), lib.order())
    val cb2 = ByteBuffer.wrap(bytes(0, 72, 0, 105)).asCharBuffer()
    show(cb2, cb2.length, cb2.isReadOnly)
    show(ByteBuffer.allocate(8).asLongBuffer().capacity(), ByteBuffer.allocate(8).asShortBuffer().capacity(), ByteBuffer.allocate(8).asDoubleBuffer().capacity(), ByteBuffer.allocate(9).asFloatBuffer().capacity())

    // Equality, hashing, comparison.
    val e1 = ByteBuffer.wrap(bytes(1, 2, 3))
    val e2 = ByteBuffer.wrap(bytes(0, 1, 2, 3)).position(1)
    show(e1 == e2, e1.hashCode() == e2.hashCode(), e1.hashCode(), e1.compareTo(e2 as ByteBuffer))
    show(e1.compareTo(ByteBuffer.wrap(bytes(1, 3))), e1.compareTo(ByteBuffer.wrap(bytes(1, 2))), e1.mismatch(ByteBuffer.wrap(bytes(1, 2, 4))), e1.mismatch(e1.duplicate()))
    show(ByteBuffer.allocate(0) == ByteBuffer.allocate(0), e1.equals("x"))

    // CharBuffer.
    val cb = CharBuffer.allocate(8)
    cb.put("hello").put('!')
    cb.flip()
    show(cb, cb.length, cb[1], cb.subSequence(1, 3), cb.isReadOnly, cb.order() == ByteOrder.nativeOrder())
    show(cb.get(), cb, cb.toString().length, cb.chars().sum())
    val sw = CharBuffer.wrap("abcdef", 1, 4)
    show(sw, sw.position(), sw.limit(), sw.capacity(), sw.isReadOnly, sw.hasArray())
    attempt("string put") { sw.put('x') }
    attempt("charAt") { sw[5] }
    val ca = charArrayOf('x', 'y', 'z')
    val wc = CharBuffer.wrap(ca)
    wc.put(1, 'Y')
    show(String(ca), wc, wc.compareTo(CharBuffer.wrap("xY")), wc == CharBuffer.wrap("xYz"))
    val ap = CharBuffer.allocate(10)
    ap.append("ab").append('c').append("wxyz", 1, 3).append(null)
    show(ap.flip(), ap.remaining())
    val src = CharBuffer.wrap("abcdef")
    val dst = CharBuffer.allocate(4)
    show(src.read(dst), dst.position(), src.position(), dst.flip())
    show(CharBuffer.allocate(0).read(CharBuffer.allocate(2)))
    attempt("cb overflow") { CharBuffer.allocate(2).put("abc") }
    val sub = CharBuffer.wrap("0123456789")
    sub.position(2)
    val ss = sub.subSequence(1, 4)
    show(ss, ss.position(), ss.limit(), ss.capacity())

    // The other typed buffers.
    val ints = IntBuffer.allocate(4)
    ints.put(5).put(intArrayOf(6, 7))
    ints.flip()
    show(ints, ints.get(), ints.get(2), ints.order() == ByteOrder.nativeOrder())
    val ia = IntArray(2)
    ints.get(ia)
    show(Arrays.toString(ia), ints.hasRemaining(), Arrays.toString(ints.array()))
    val lb = LongBuffer.wrap(longArrayOf(9L, 8L, 7L))
    show(lb, lb.get(1), lb.slice(1, 2).get(0), lb.compareTo(LongBuffer.wrap(longArrayOf(9L, 9L))))
    val db = DoubleBuffer.wrap(doubleArrayOf(1.0, java.lang.Double.NaN))
    show(db.get(1), db == DoubleBuffer.wrap(doubleArrayOf(1.0, java.lang.Double.NaN)), FloatBuffer.allocate(2).put(1.5f).flip(), ShortBuffer.wrap(shortArrayOf(3, 4)).get(1))
    val ints2 = IntBuffer.allocate(3)
    ints2.put(IntBuffer.wrap(intArrayOf(1, 2)))
    show(ints2, Arrays.toString(ints2.array()))
    attempt("put self") { ints2.put(ints2) }
    show(ints2.duplicate().compact(), ints2.asReadOnlyBuffer())

    // Charsets over buffers.
    val enc = StandardCharsets.UTF_8.encode("hé!")
    show(enc.remaining(), rest(enc))
    val dec = StandardCharsets.UTF_8.decode(ByteBuffer.wrap(bytes(104, -61, -87, 33)))
    show(dec, dec.remaining())
    show(StandardCharsets.UTF_8.decode(ByteBuffer.wrap(bytes(104, -1, 105))))
    show(rest(StandardCharsets.UTF_16.encode("A")), rest(StandardCharsets.US_ASCII.encode("aé")))
    show(Charset.forName("UTF-16LE").decode(ByteBuffer.wrap(bytes(65, 0, 66, 0))))

    val decoder = StandardCharsets.UTF_8.newDecoder()
    attempt("malformed") { decoder.decode(ByteBuffer.wrap(bytes(104, -1))) }
    show(decoder.decode(ByteBuffer.wrap(bytes(111, 107))))
    decoder.reset()
    val out = CharBuffer.allocate(2)
    val inp = ByteBuffer.wrap(bytes(97, 98, 99, -30, -126))
    var r = decoder.decode(inp, out, false)
    show(r, r.isOverflow, inp.position(), out.flip())
    out.clear()
    r = decoder.decode(inp, out, false)
    show(r, r.isUnderflow, inp.position(), out.position())
    r = decoder.decode(inp, out, true)
    show(r, r.isMalformed, r.isError, r.length(), inp.position())
    attempt("throwException") { r.throwException(); "no" }
    attempt("underflow length") { CoderResult.UNDERFLOW.length() }
    show(CoderResult.malformedForLength(2), CoderResult.unmappableForLength(1), CoderResult.OVERFLOW, decoder.flush(out))

    val encoder = StandardCharsets.US_ASCII.newEncoder()
    attempt("unmappable") { encoder.encode(CharBuffer.wrap("aé")) }
    encoder.onUnmappableCharacter(CodingErrorAction.REPLACE)
    show(rest(encoder.encode(CharBuffer.wrap("aéb"))))
    encoder.onUnmappableCharacter(CodingErrorAction.IGNORE)
    show(rest(encoder.encode(CharBuffer.wrap("aéb"))))
    val e8 = StandardCharsets.UTF_8.newEncoder()
    val bo = ByteBuffer.allocate(3)
    val ci = CharBuffer.wrap("a€b")
    val er = e8.encode(ci, bo, true)
    show(er, ci.position(), bo.position())
    attempt("lone surrogate") { StandardCharsets.UTF_8.newEncoder().encode(CharBuffer.wrap("a" + 0xD800.toChar())) }
    show(rest(StandardCharsets.UTF_8.encode("a" + 0xD800.toChar())))

    // Reading into a CharBuffer.
    val rd = java.io.StringReader("readable")
    val target = CharBuffer.allocate(5)
    show(rd.read(target), target.flip())
    val isr = java.io.InputStreamReader(java.io.ByteArrayInputStream(bytes(120, 121)), StandardCharsets.UTF_8)
    val t2 = CharBuffer.allocate(4)
    show(isr.read(t2), isr.read(t2), t2.flip())
    show(java.util.BitSet.valueOf(LongBuffer.wrap(longArrayOf(5L))), java.util.BitSet.valueOf(ByteBuffer.wrap(bytes(3, 1))))
    val crc = java.util.zip.CRC32()
    crc.update(ByteBuffer.wrap(bytes(1, 2, 3)))
    show(crc.value)
}

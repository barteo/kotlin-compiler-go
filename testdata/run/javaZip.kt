import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.nio.ByteBuffer
import java.nio.charset.StandardCharsets
import java.nio.file.Files
import java.nio.file.Path
import java.util.ArrayList
import java.util.Arrays
import java.util.Collections
import java.util.Comparator
import java.util.TreeMap
import java.util.regex.Matcher
import java.util.regex.Pattern
import java.util.jar.Attributes
import java.util.jar.JarEntry
import java.util.jar.JarFile
import java.util.jar.JarInputStream
import java.util.jar.JarOutputStream
import java.util.jar.Manifest
import java.util.zip.Adler32
import java.util.zip.CRC32
import java.util.zip.CRC32C
import java.util.zip.CheckedInputStream
import java.util.zip.CheckedOutputStream
import java.util.zip.DataFormatException
import java.util.zip.Deflater
import java.util.zip.DeflaterInputStream
import java.util.zip.DeflaterOutputStream
import java.util.zip.GZIPInputStream
import java.util.zip.GZIPOutputStream
import java.util.zip.Inflater
import java.util.zip.InflaterInputStream
import java.util.zip.InflaterOutputStream
import java.util.zip.ZipEntry
import java.util.zip.ZipFile
import java.util.zip.ZipInputStream
import java.util.zip.ZipOutputStream

var base = ""

// Only Java API and Kotlin's built-in members, so the no-stdlib variant
// runs too.
fun replace(s: String, a: String, b: String): String =
    Pattern.compile(Pattern.quote(a)).matcher(s).replaceAll(Matcher.quoteReplacement(b))

fun rel(s: String): String = if (base == "") s else replace(s, base, "<tmp>")

fun bytes(s: String): ByteArray {
    val bb = StandardCharsets.UTF_8.encode(s)
    val b = ByteArray(bb.remaining())
    bb.get(b)
    return b
}

fun str(b: ByteArray, off: Int, len: Int): String = StandardCharsets.UTF_8.decode(ByteBuffer.wrap(b, off, len)).toString()

fun str(b: ByteArray): String = str(b, 0, b.size)

fun repeat(s: String, n: Int): String {
    val sb = StringBuilder()
    for (i in 1..n) sb.append(s)
    return sb.toString()
}

fun attempt(name: String, f: () -> Any?) {
    try {
        println(name + ": " + f())
    } catch (e: Exception) {
        println(name + " threw " + rel(e.toString()))
    }
}

fun text(): ByteArray {
    val sb = StringBuilder()
    for (i in 0..399) {
        sb.append("line ").append(i).append(": the quick brown fox ").append(i * 7919 % 1000).append('\n')
    }
    return bytes(sb.toString())
}

fun crc(b: ByteArray): Long {
    val c = CRC32()
    c.update(b)
    return c.value
}

fun deflaterInflater() {
    val data = text()
    val d = Deflater()
    d.setInput(data)
    d.finish()
    val out = ByteArrayOutputStream()
    val buf = ByteArray(100)
    while (!d.finished()) {
        val n = d.deflate(buf)
        out.write(buf, 0, n)
    }
    println("deflater in=" + d.bytesRead + " adler=" + d.adler + " smaller=" + (d.bytesWritten < data.size))
    d.end()
    val comp = out.toByteArray()

    val inf = Inflater()
    inf.setInput(comp, 0, 10)
    val res = ByteArrayOutputStream()
    var off = 10
    while (!inf.finished()) {
        val n = inf.inflate(buf)
        res.write(buf, 0, n)
        if (n == 0 && inf.needsInput()) {
            val k = Math.min(17, comp.size - off)
            inf.setInput(comp, off, k)
            off += k
        }
    }
    println("inflater same=" + Arrays.equals(res.toByteArray(), data) + " read=" + (inf.bytesRead == comp.size.toLong()) +
        " written=" + inf.bytesWritten + " remaining=" + inf.remaining + " adler=" + inf.adler)
    inf.end()

    // nowrap, and an empty input
    val d2 = Deflater(Deflater.BEST_COMPRESSION, true)
    d2.setInput(bytes("abcabcabcabc"))
    d2.finish()
    val n2 = d2.deflate(buf)
    val i2 = Inflater(true)
    i2.setInput(buf, 0, n2)
    val out2 = ByteArray(100)
    val m2 = i2.inflate(out2)
    println("nowrap: " + str(out2, 0, m2) + " finished=" + i2.finished())

    val d3 = Deflater()
    d3.finish()
    val n3 = d3.deflate(buf)
    val i3 = Inflater()
    i3.setInput(buf, 0, n3)
    println("empty: " + i3.inflate(out2) + " finished=" + i3.finished())

    // dictionaries
    val dict = bytes("the quick brown fox ")
    val d4 = Deflater()
    d4.setDictionary(dict)
    d4.setInput(data)
    d4.finish()
    val c4 = ByteArrayOutputStream()
    while (!d4.finished()) c4.write(buf, 0, d4.deflate(buf))
    val i4 = Inflater()
    i4.setInput(c4.toByteArray())
    val ad = Adler32()
    ad.update(dict)
    println("needsDictionary: " + i4.inflate(buf) + " " + i4.needsDictionary() + " " + (i4.adler == ad.value.toInt()))
    attempt("wrong dictionary") { i4.setDictionary(bytes("nope")); "ok" }
    i4.setDictionary(dict)
    val r4 = ByteArrayOutputStream()
    while (!i4.finished()) r4.write(buf, 0, i4.inflate(buf))
    println("dictionary same=" + Arrays.equals(r4.toByteArray(), data))

    // bad data
    val i5 = Inflater()
    i5.setInput(byteArrayOf(1, 2, 3, 4))
    attempt("bad header") { i5.inflate(buf) }
    attempt("ended") { i5.end(); i5.inflate(buf) }
}

fun streams() {
    val data = text()
    val bo = ByteArrayOutputStream()
    val dos = DeflaterOutputStream(bo)
    dos.write(data)
    dos.close()
    val back = InflaterInputStream(ByteArrayInputStream(bo.toByteArray())).readAllBytes()
    println("deflater streams same=" + Arrays.equals(back, data))

    val go = ByteArrayOutputStream()
    val gos = GZIPOutputStream(go)
    gos.write(data, 0, 1000)
    gos.write(data, 1000, data.size - 1000)
    gos.close()
    val gz = go.toByteArray()
    println("gzip magic=" + (gz[0].toInt() and 255) + "," + (gz[1].toInt() and 255) + " method=" + gz[2])
    val gi = GZIPInputStream(ByteArrayInputStream(gz))
    val first = ByteArray(5)
    println("gzip read=" + gi.read(first) + " " + str(first) + " rest=" + gi.readAllBytes().size + " eof=" + gi.read())
    gi.close()

    // two members
    val two = ByteArrayOutputStream()
    two.write(gz)
    val gos2 = GZIPOutputStream(two)
    gos2.write(bytes("second member"))
    gos2.close()
    val all = GZIPInputStream(ByteArrayInputStream(two.toByteArray())).readAllBytes()
    println("gzip members: " + all.size + " " + str(all, data.size, all.size - data.size))

    attempt("not gzip") { GZIPInputStream(ByteArrayInputStream(data)) }
    val bad = Arrays.copyOf(gz, gz.size)
    bad[bad.size - 5] = (bad[bad.size - 5] + 1).toByte()
    attempt("corrupt trailer") { GZIPInputStream(ByteArrayInputStream(bad)).readAllBytes().size }
    attempt("truncated") { GZIPInputStream(ByteArrayInputStream(Arrays.copyOf(gz, gz.size / 2))).readAllBytes().size }
    attempt("closed") { val s = InflaterInputStream(ByteArrayInputStream(bo.toByteArray())); s.close(); s.read() }

    val di = DeflaterInputStream(ByteArrayInputStream(data)).readAllBytes()
    val io = ByteArrayOutputStream()
    val ios = InflaterOutputStream(io)
    ios.write(di)
    ios.close()
    println("deflater input / inflater output same=" + Arrays.equals(io.toByteArray(), data))

    val co = CheckedOutputStream(ByteArrayOutputStream(), CRC32())
    co.write(data)
    val ci = CheckedInputStream(ByteArrayInputStream(data), CRC32C())
    ci.readAllBytes()
    val c32c = CRC32C()
    c32c.update(data, 0, data.size)
    println("checked crc=" + (co.checksum.value == crc(data)) + " crc32c=" + (ci.checksum.value == c32c.value) + " " + c32c.value)
    val cc = CRC32C()
    cc.update(bytes("123456789"))
    println("crc32c check value=" + java.lang.Long.toHexString(cc.value))
}

fun entryInfo(e: ZipEntry): String =
    e.name + " dir=" + e.isDirectory + " size=" + e.size + (if (e.isDirectory) "" else " method=" + e.method) + " crc=" + java.lang.Long.toHexString(e.crc)

fun zipStreams(): ByteArray {
    val data = text()
    val bo = ByteArrayOutputStream()
    val zo = ZipOutputStream(bo)
    zo.setComment("archive comment")
    zo.putNextEntry(ZipEntry("dir/"))
    zo.closeEntry()
    val e = ZipEntry("dir/text.txt")
    e.time = 1700000000000L
    e.comment = "entry comment"
    zo.putNextEntry(e)
    zo.write(data)
    val s = ZipEntry("stored.bin")
    val sb = bytes("stored bytes")
    s.method = ZipEntry.STORED
    s.size = sb.size.toLong()
    s.crc = crc(sb)
    zo.putNextEntry(s)
    zo.write(sb)
    zo.putNextEntry(ZipEntry("empty.txt"))
    attempt("duplicate") { zo.putNextEntry(ZipEntry("empty.txt")); "ok" }
    val bad = ZipEntry("bad.bin")
    bad.method = ZipEntry.STORED
    attempt("stored without size") { zo.putNextEntry(bad); "ok" }
    zo.close()
    attempt("write after close") { zo.write(1); "ok" }
    attempt("no entry") { val z = ZipOutputStream(ByteArrayOutputStream()); z.write(1); "ok" }
    val zip = bo.toByteArray()

    val zi = ZipInputStream(ByteArrayInputStream(zip))
    while (true) {
        val x = zi.nextEntry ?: break
        val content = zi.readAllBytes()
        println("stream entry " + x.name + " dir=" + x.isDirectory + " read=" + content.size + " same=" +
            (x.name != "dir/text.txt" || Arrays.equals(content, data)) + " size=" + x.size + " crc=" + java.lang.Long.toHexString(x.crc))
    }
    println("stream after end: " + zi.nextEntry)
    zi.close()

    // skipping entries without reading
    val zi2 = ZipInputStream(ByteArrayInputStream(zip))
    val names = ArrayList<String>()
    while (true) names.add((zi2.nextEntry ?: break).name)
    println("names: " + names)
    return zip
}

fun zipFile(zip: ByteArray, dir: Path) {
    val f = dir.resolve("a.zip").toFile()
    Files.write(f.toPath(), zip)
    val zf = ZipFile(f)
    println("zipfile size=" + zf.size() + " comment=" + zf.comment + " name=" + rel(zf.name))
    val es = zf.entries()
    while (es.hasMoreElements()) {
        val e = es.nextElement()
        println("  " + entryInfo(e) + " comment=" + e.comment)
    }
    println("  stream: " + zf.stream().map { it.name }.toList())
    val t = zf.getEntry("dir/text.txt")
    println("time=" + t.time + " " + t.lastModifiedTime)
    println("content same=" + Arrays.equals(zf.getInputStream(t).readAllBytes(), text()))
    println("stored: " + str(zf.getInputStream(zf.getEntry("stored.bin")).readAllBytes()))
    println("dir lookup: " + zf.getEntry("dir") + " missing: " + zf.getEntry("nope"))
    zf.close()
    attempt("closed zipfile") { zf.size() }
    attempt("missing zipfile") { ZipFile(dir.resolve("none.zip").toFile()) }
    val notZip = dir.resolve("not.zip")
    Files.write(notZip, bytes("hello"))
    attempt("not a zip") { ZipFile(notZip.toString()) }
}

fun manifests() {
    val m = Manifest()
    val main = m.mainAttributes
    main.put(Attributes.Name.MANIFEST_VERSION, "1.0")
    main.putValue("Created-By", "kc test")
    main.put(Attributes.Name.MAIN_CLASS, "demo.MainKt")
    main.putValue("Long-Value", repeat("x", 150))
    val a = Attributes()
    a.putValue("Sealed", "true")
    m.entries.put("demo/", a)
    val bo = ByteArrayOutputStream()
    m.write(bo)
    print(replace(str(bo.toByteArray()), "\r\n", "|\n"))
    val m2 = Manifest(ByteArrayInputStream(bo.toByteArray()))
    println("read back equal=" + (m == m2) + " main=" + m2.mainAttributes.getValue("main-class") + " long=" + m2.mainAttributes.getValue("Long-Value").length)
    println("entry: " + m2.getAttributes("demo/").getValue(Attributes.Name.SEALED))
    println("name equality: " + (Attributes.Name("main-class") == Attributes.Name.MAIN_CLASS) + " " + Attributes.Name("X-Y").toString() +
        " hash=" + (Attributes.Name("abc").hashCode() == Attributes.Name("ABC").hashCode()))
    attempt("bad name") { Attributes.Name("a b") }
    attempt("put non-name") { Attributes().put("k", "v") }
    attempt("bad manifest") { Manifest(ByteArrayInputStream(bytes("Manifest-Version 1.0\n"))) }
    attempt("misplaced continuation") { Manifest(ByteArrayInputStream(bytes(" x\n"))) }
    attempt("bad section") { Manifest(ByteArrayInputStream(bytes("A: b\n\nNope: x\n"))) }
    val noVersion = Manifest()
    noVersion.mainAttributes.putValue("Foo", "bar")
    val nb = ByteArrayOutputStream()
    noVersion.write(nb)
    println("without version: " + replace(str(nb.toByteArray()), "\r\n", "|"))
    val keys = TreeMap<Any, Any>(Comparator { a, b -> a.toString().compareTo(b.toString()) })
    keys.putAll(m2.mainAttributes)
    keys.remove(Attributes.Name("Long-Value"))
    println("main keys: " + keys)
}

fun jars(dir: Path) {
    val m = Manifest()
    m.mainAttributes.put(Attributes.Name.MANIFEST_VERSION, "1.0")
    m.mainAttributes.put(Attributes.Name.MULTI_RELEASE, "true")
    val sec = Attributes()
    sec.putValue("Section-Key", "v")
    m.entries.put("a/B.class", sec)
    val f = dir.resolve("t.jar")
    val jo = JarOutputStream(Files.newOutputStream(f), m)
    jo.putNextEntry(JarEntry("a/B.class"))
    jo.write(bytes("\u00ca"), 0, 2)
    jo.write(1)
    jo.write(2)
    jo.putNextEntry(JarEntry("a/c.txt"))
    jo.write(bytes("c"))
    jo.close()
    val jf = JarFile(f.toFile())
    println("jar entries: " + jf.stream().map { it.name }.toList() + " multiRelease=" + jf.isMultiRelease)
    println("jar main: " + jf.manifest.mainAttributes.getValue(Attributes.Name.MANIFEST_VERSION) + " " + JarFile.MANIFEST_NAME)
    val b = jf.getJarEntry("a/B.class")
    println("jar entry attrs: " + b.attributes?.getValue("Section-Key") + " " + jf.getJarEntry("a/c.txt").attributes + " " + (b is JarEntry))
    println("jar read: " + jf.getInputStream(b).readAllBytes().size)
    jf.close()

    val ji = JarInputStream(Files.newInputStream(f))
    println("jarstream manifest: " + ji.manifest?.mainAttributes?.getValue("Multi-Release"))
    while (true) {
        val e = ji.nextJarEntry ?: break
        println("  " + e.name + " attrs=" + e.attributes?.getValue("Section-Key") + " " + ji.readAllBytes().size)
    }
    ji.close()

    val plain = dir.resolve("plain.jar")
    val po = JarOutputStream(Files.newOutputStream(plain))
    po.putNextEntry(ZipEntry("x.txt"))
    po.write(1)
    po.close()
    val pf = JarFile(plain.toString())
    println("plain jar manifest: " + pf.manifest + " " + pf.isMultiRelease)
    pf.close()
}

fun main() {
    deflaterInflater()
    streams()
    val zip = zipStreams()
    val dir = Files.createTempDirectory("kczip")
    base = dir.toString()
    try {
        zipFile(zip, dir)
        jars(dir)
    } finally {
        Files.walk(dir).sorted(Collections.reverseOrder()).forEach { Files.delete(it) }
    }
    base = ""
    manifests()
}

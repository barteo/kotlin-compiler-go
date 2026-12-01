import java.net.URI
import java.net.URISyntaxException
import java.io.StringReader
import java.io.StringWriter
import java.security.MessageDigest
import java.util.*
import java.util.zip.CRC32

enum class Color { RED, GREEN, BLUE, CYAN, MAGENTA }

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

fun bytes(s: String): ByteArray {
    val b = ByteArray(s.length)
    for (i in 0 until s.length) b[i] = s[i].code.toByte()
    return b
}

fun str(b: ByteArray): String {
    val sb = StringBuilder()
    for (x in b) sb.append((x.toInt() and 255).toChar())
    return sb.toString()
}

fun hex(b: ByteArray): String {
    val sb = StringBuilder()
    for (x in b) {
        val v = x.toInt() and 255
        sb.append("0123456789abcdef"[v shr 4]).append("0123456789abcdef"[v and 15])
    }
    return sb.toString()
}

fun uri(s: String) {
    try {
        val u = URI(s)
        show(u, u.scheme, u.rawSchemeSpecificPart, u.authority, u.userInfo, u.host, u.port, u.rawPath, u.path, u.query, u.fragment, u.isAbsolute, u.isOpaque)
    } catch (e: URISyntaxException) {
        show("error", e.message, e.index, e.reason)
    }
}

fun main() {
    // UUID
    val u = UUID.fromString("123e4567-e89b-12d3-a456-426614174000")
    show(u, u.version(), u.variant(), u.mostSignificantBits, u.leastSignificantBits, u.hashCode())
    show(UUID.nameUUIDFromBytes(bytes("kc")), UUID(1L, 2L), u.compareTo(UUID(0L, 0L)))
    show(UUID.randomUUID().version())

    // Base64
    val data = bytes("Hello, kc run!?>")
    val enc = Base64.getEncoder().encodeToString(data)
    show(enc, str(Base64.getDecoder().decode(enc)), Base64.getUrlEncoder().withoutPadding().encodeToString(data))
    val mime = Base64.getMimeEncoder().encodeToString(ByteArray(60))
    show(mime.length, mime.substring(0, 76), mime[76].code, mime[77].code, mime.substring(78))
    try {
        Base64.getDecoder().decode("abc")
    } catch (e: IllegalArgumentException) {
        show("error", e.message)
    }

    // StringTokenizer
    val st = StringTokenizer("a, b;;c", ",; ", true)
    val sb = StringBuilder()
    show(st.countTokens())
    while (st.hasMoreTokens()) sb.append('<').append(st.nextToken()).append('>')
    show(sb)
    val st2 = StringTokenizer("  one two  three ")
    show(st2.countTokens(), st2.nextToken(), st2.nextToken("e"), st2.hasMoreElements())

    // EnumSet
    val s1 = EnumSet.of(Color.BLUE, Color.RED)
    show(s1, EnumSet.complementOf(s1), EnumSet.range(Color.GREEN, Color.CYAN), EnumSet.noneOf(Color::class.java), EnumSet.allOf(Color::class.java).size)
    s1.add(Color.MAGENTA)
    s1.remove(Color.RED)
    show(s1, s1.contains(Color.BLUE), s1.contains(Color.RED), EnumSet.copyOf(s1) == s1)

    // Properties
    val p = Properties()
    p.load(StringReader("# comment\na=1\nb : two words\\\n   continued\nc\\ d=\\u0041\\t!\n! bang\n"))
    show(p.getProperty("a"), p.getProperty("b"), p.getProperty("c d"), p.getProperty("zz", "dflt"), p.size)
    val p2 = Properties(p)
    p2.setProperty("a", "override")
    show(p2.getProperty("a"), p2.getProperty("b"), p2.stringPropertyNames().size)
    val w = StringWriter()
    val p3 = Properties()
    p3.setProperty("key=1", "v:a l\nue")
    p3.setProperty("ü", "é")
    p3.store(w, null)
    val out = w.toString()
    var nl = 0
    while (out[nl] != '\n') nl++
    print(out.substring(nl + 1))

    // URI
    uri("http://user:pw@Example.com:8080/a/b/../c%20d?q=1&r=2#frag")
    uri("mailto:someone@example.com")
    uri("../rel/path?x")
    uri("file:///tmp/x")
    uri("urn:isbn:096139210x")
    uri("http://[::1]:80/")
    uri("http://host with space/")
    uri("http://h/%zz")
    uri(":nope")
    uri("ht^tp://x")
    val base = URI("http://a/b/c/d;p?q")
    for (r in arrayOf("g", "./g", "g/", "/g", "//g", "?y", "g?y", "#s", "g#s", "..", "../g", "../..", "../../g")) {
        print(base.resolve(r))
        print(" ")
    }
    println()
    show(URI("/a/./b/../c/").normalize(), URI("a:b/../c").normalize(), URI("x/../y:z").normalize())
    show(URI("http://a/b/").relativize(URI("http://a/b/c/d")), URI("http://a/b").relativize(URI("http://x/b/c")))
    show(URI("http", "u", "h", 81, "/p a", "q b", "f c"), URI("http", "h", "/é", "f"), URI("s", "ssp?x", null))
    show(URI("HTTP://H/%2a") == URI("http://h/%2A"), URI("http://h/a").hashCode() == URI("HTTP://H/a").hashCode(), URI("a:b") < URI("a:c"))
    show(URI("http://h/x").toURL(), URI("http://h/é").toASCIIString())
    try {
        URI.create("bad uri")
    } catch (e: IllegalArgumentException) {
        show(e.message, e.cause is URISyntaxException)
    }
    try {
        URI("http", "h", "rel", null)
    } catch (e: URISyntaxException) {
        show(e.message)
    }

    // CRC32 and MessageDigest
    val crc = CRC32()
    crc.update(bytes("The quick brown fox"))
    show(crc.value)
    for (alg in arrayOf("MD5", "SHA-1", "SHA-256", "SHA-512")) {
        show(alg, hex(MessageDigest.getInstance(alg).digest(bytes("abc"))))
    }
}

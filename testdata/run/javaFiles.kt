import java.io.File
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.channels.FileChannel
import java.nio.charset.StandardCharsets
import java.nio.file.*
import java.nio.file.attribute.BasicFileAttributes
import java.nio.file.attribute.FileTime
import java.nio.file.attribute.PosixFilePermissions
import java.util.ArrayList
import java.util.Arrays
import java.util.Collections
import java.util.concurrent.TimeUnit
import java.util.stream.Collectors

var base: Path = Paths.get("")

fun rel(s: String): String =
    if (base.toString() == "") s
    else java.util.regex.Pattern.compile(java.util.regex.Pattern.quote(base.toString())).matcher(s).replaceAll("<tmp>")

fun attempt(name: String, f: () -> Any?) {
    try {
        println(name + ": " + f())
    } catch (e: Exception) {
        println(name + " threw " + rel(e.toString()))
    }
}

fun names(ps: java.util.stream.Stream<Path>): String {
    val xs = ArrayList<String>()
    ps.forEach { p -> xs.add(base.relativize(p).toString()) }
    Collections.sort(xs)
    return xs.toString()
}

fun pathAlgebra() {
    val p = Paths.get("/a/b/../c/./d.txt")
    println(p.toString() + " " + p.fileName + " " + p.parent + " " + p.root + " " + p.nameCount)
    println(p.normalize().toString() + " " + p.getName(1) + " " + p.subpath(1, 3) + " " + p.isAbsolute)
    val q = Paths.get("x", "y", "", "z")
    println(q.toString() + " " + q.isAbsolute + " " + q.root + " " + q.parent + " " + q.resolve("w") + " " + q.resolve("/abs"))
    println(q.resolveSibling("s").toString() + " " + Paths.get("a/b").relativize(Paths.get("a/c/d")) + " " + Paths.get("/a/b").relativize(Paths.get("/a")))
    println(Paths.get("a/b/c").startsWith("a/b").toString() + " " + Paths.get("a/b/c").startsWith("a/bc") + " " + Paths.get("a/b/c").endsWith("b/c") + " " + Paths.get("/a/b").startsWith("/"))
    val e = Paths.get("")
    println("[" + e + "] " + e.nameCount + " [" + e.fileName + "] " + e.parent + " " + Paths.get("/").nameCount + " " + Paths.get("/").fileName)
    val parts = ArrayList<String>()
    for (n in Paths.get("/u/v/w")) parts.add(n.toString())
    println(parts.toString() + " " + Paths.get("a//b/").toString() + " " + Path.of("m", "n").toString())
    println(Paths.get("../x/../../y").normalize().toString() + " " + Paths.get("/../x").normalize().toString())
    println(Paths.get("a").compareTo(Paths.get("b")).toString() + " " + Paths.get("a").equals(Paths.get("a")) + " " + (Paths.get("a/b").hashCode() == Paths.get("a/b").hashCode()))
    attempt("getName out of range") { Paths.get("a/b").getName(5) }
    attempt("relativize mixed") { Paths.get("/a").relativize(Paths.get("b")) }
    try {
        Paths.get("a\u0000b")
    } catch (e: InvalidPathException) {
        println("nul: " + e.reason + " " + e.index + " " + e.input.length)
    }
    println(File("q/r.txt").toPath().toString() + " " + Paths.get("q/r.txt").toFile().path)
    println(Paths.get("/tmp/x y").toUri().toString())
    val fs = FileSystems.getDefault()
    println(fs.separator + " " + fs.getPath("a", "b") + " " + fs.isOpen + " " + fs.isReadOnly)
    val m = fs.getPathMatcher("glob:*.{kt,java}")
    val m2 = fs.getPathMatcher("glob:**/*.txt")
    val m3 = fs.getPathMatcher("regex:[a-c]+\\.md")
    println(m.matches(Paths.get("A.kt")).toString() + " " + m.matches(Paths.get("dir/A.kt")) + " " + m.matches(Paths.get("A.java")) + " " + m.matches(Paths.get("A.kts")))
    println(m2.matches(Paths.get("a/b/c.txt")).toString() + " " + m2.matches(Paths.get("c.txt")) + " " + m3.matches(Paths.get("abc.md")) + " " + m3.matches(Paths.get("abd.md")))
    val m4 = fs.getPathMatcher("glob:f?[!x]o.*")
    println(m4.matches(Paths.get("fzyo.c")).toString() + " " + m4.matches(Paths.get("fzxo.c")))
}

fun readWrite() {
    val f = base.resolve("a.txt")
    Files.writeString(f, "héllo\nworld\n")
    println(Files.readString(f) + "|" + Files.size(f) + " " + Files.exists(f) + " " + Files.isRegularFile(f) + " " + Files.isDirectory(f))
    Files.write(f, Arrays.asList("one", "two"), StandardCharsets.UTF_8, StandardOpenOption.APPEND)
    println(Files.readAllLines(f).toString())
    println(Files.lines(f).filter { it.length == 3 }.collect(Collectors.toList()).toString())
    Files.write(f, byteArrayOf(65, 66, 13, 10, 67))
    println(Arrays.toString(Files.readAllBytes(f)) + " " + Files.readAllLines(f))
    Files.write(f, byteArrayOf(-1, -2))
    attempt("malformed") { Files.readString(f) }
    attempt("read missing") { Files.readAllBytes(base.resolve("nope")) }
    attempt("create_new existing") { Files.write(f, byteArrayOf(1), StandardOpenOption.CREATE_NEW) }
    attempt("write READ") { Files.newOutputStream(f, StandardOpenOption.READ) }
    attempt("read APPEND") { Files.newInputStream(f, StandardOpenOption.APPEND) }
    attempt("append missing") { Files.write(base.resolve("nope"), byteArrayOf(1), StandardOpenOption.APPEND) }
    val w = Files.newBufferedWriter(base.resolve("b.txt"))
    w.write("line 1")
    w.newLine()
    w.write("line 2")
    w.close()
    val r = Files.newBufferedReader(base.resolve("b.txt"))
    println(r.readLine() + "/" + r.readLine() + "/" + r.readLine())
    r.close()
    val out = Files.newOutputStream(base.resolve("c.bin"))
    out.write(byteArrayOf(1, 2, 3))
    out.close()
    val inp = Files.newInputStream(base.resolve("c.bin"))
    println(inp.read().toString() + " " + Arrays.toString(inp.readAllBytes()))
    inp.close()
    println(Files.mismatch(base.resolve("c.bin"), base.resolve("c.bin")).toString() + " " + Files.mismatch(base.resolve("c.bin"), f))
}

fun dirs() {
    val d = base.resolve("d1/d2/d3")
    Files.createDirectories(d)
    println(Files.isDirectory(d).toString() + " " + Files.createDirectories(d).equals(d))
    attempt("createDirectory existing") { Files.createDirectory(d) }
    attempt("createFile in missing") { Files.createFile(base.resolve("m/x")) }
    Files.writeString(d.resolve("f1.txt"), "1")
    Files.writeString(base.resolve("d1/f2.kt"), "22")
    Files.writeString(base.resolve("d1/d2/f3.txt"), "333")
    attempt("delete non-empty") { Files.delete(base.resolve("d1")) }
    attempt("delete missing") { Files.delete(base.resolve("missing")) }
    println(Files.deleteIfExists(base.resolve("missing")))
    println(names(Files.list(base.resolve("d1"))))
    println(names(Files.walk(base.resolve("d1"))))
    println(names(Files.walk(base.resolve("d1"), 1)))
    val txt = FileSystems.getDefault().getPathMatcher("glob:**.txt")
    println(names(Files.find(base.resolve("d1"), 10, { p, a -> a.isRegularFile && txt.matches(p) })))
    val ds = Files.newDirectoryStream(base.resolve("d1"), "*.kt")
    val got = ArrayList<Path>()
    for (p in ds) got.add(p)
    ds.close()
    println(names(got.stream()))
    val seen = ArrayList<String>()
    Files.walkFileTree(base.resolve("d1"), object : SimpleFileVisitor<Path>() {
        override fun preVisitDirectory(dir: Path, attrs: BasicFileAttributes): FileVisitResult {
            seen.add("pre " + base.relativize(dir))
            return if (dir.fileName.toString() == "d3") FileVisitResult.SKIP_SUBTREE else FileVisitResult.CONTINUE
        }

        override fun visitFile(file: Path, attrs: BasicFileAttributes): FileVisitResult {
            seen.add("file " + base.relativize(file) + " " + attrs.size())
            return FileVisitResult.CONTINUE
        }

        override fun postVisitDirectory(dir: Path, exc: IOException?): FileVisitResult {
            seen.add("post " + base.relativize(dir))
            return FileVisitResult.CONTINUE
        }
    })
    Collections.sort(seen)
    println(seen)
    attempt("list a file") { Files.list(base.resolve("d1/f2.kt")) }
    attempt("walk negative") { Files.walk(base.resolve("d1"), -1) }
}

fun copyMove() {
    val a = base.resolve("src.txt")
    val b = base.resolve("dst.txt")
    Files.writeString(a, "payload")
    Files.copy(a, b)
    println(Files.readString(b))
    attempt("copy existing") { Files.copy(a, b) }
    Files.writeString(a, "payload 2")
    Files.copy(a, b, StandardCopyOption.REPLACE_EXISTING)
    println(Files.readString(b))
    val c = base.resolve("moved.txt")
    Files.move(b, c)
    println(Files.exists(b).toString() + " " + Files.readString(c))
    attempt("move missing") { Files.move(b, c) }
    attempt("move existing") { Files.move(a, c) }
    Files.move(a, c, StandardCopyOption.REPLACE_EXISTING, StandardCopyOption.ATOMIC_MOVE)
    println(Files.notExists(a).toString() + " " + Files.readString(c))
    println(Files.isSameFile(c, base.resolve("./moved.txt")))
    val n = Files.copy(java.io.ByteArrayInputStream(byteArrayOf(9, 8, 7)), base.resolve("stream.bin"))
    println(n.toString() + " " + Arrays.toString(Files.readAllBytes(base.resolve("stream.bin"))))
    val bo = java.io.ByteArrayOutputStream()
    println(Files.copy(c, bo).toString() + " " + bo)
}

fun attributes() {
    val f = base.resolve("t.txt")
    Files.writeString(f, "12345")
    Files.setLastModifiedTime(f, FileTime.fromMillis(86400000L + 1500))
    val t = Files.getLastModifiedTime(f)
    println(t.toString() + " " + t.toMillis() + " " + t.to(TimeUnit.SECONDS))
    val a = Files.readAttributes(f, BasicFileAttributes::class.java)
    println(a.size().toString() + " " + a.isRegularFile + " " + a.isDirectory + " " + a.isSymbolicLink + " " + a.lastModifiedTime())
    val m = Files.readAttributes(f, "size,lastModifiedTime")
    println(m["size"].toString() + " " + m["lastModifiedTime"])
    println(Files.getAttribute(f, "basic:size"))
    println(FileTime.fromMillis(0).toString() + " " + FileTime.from(1, TimeUnit.DAYS) + " " + FileTime.from(1234567, TimeUnit.MICROSECONDS) + " " + FileTime.fromMillis(-1))
    println(FileTime.fromMillis(1000).equals(FileTime.from(1, TimeUnit.SECONDS)).toString() + " " + FileTime.fromMillis(1000).compareTo(FileTime.from(999999, TimeUnit.MICROSECONDS)))
    println(FileTime.from(1999, TimeUnit.MILLISECONDS).to(TimeUnit.SECONDS).toString() + " " + FileTime.from(-1999, TimeUnit.MILLISECONDS).to(TimeUnit.SECONDS))
    Files.setPosixFilePermissions(f, PosixFilePermissions.fromString("rw-r-----"))
    println(PosixFilePermissions.toString(Files.getPosixFilePermissions(f)))
    attempt("bad view") { Files.readAttributes(f, "acl:*") }
    attempt("bad attr") { Files.getAttribute(f, "basic:nope") }
}

fun channels() {
    val f = base.resolve("ch.bin")
    val ch = FileChannel.open(f, StandardOpenOption.CREATE, StandardOpenOption.WRITE, StandardOpenOption.READ)
    val w = ByteBuffer.allocate(8)
    w.putInt(0x01020304).putInt(5)
    w.flip()
    println(ch.write(w).toString() + " " + ch.position() + " " + ch.size())
    ch.position(2)
    val r = ByteBuffer.allocate(4)
    println(ch.read(r).toString() + " " + r.position() + " " + r.get(0) + " " + r.get(1))
    r.clear()
    println(ch.read(r, 6).toString() + " " + ch.read(ByteBuffer.allocate(4), 100))
    ch.truncate(4)
    println(ch.size().toString() + " " + ch.position() + " " + ch.isOpen)
    val lock = ch.lock()
    println(lock.isValid.toString() + " " + lock.isShared + " " + lock.position())
    lock.release()
    ch.close()
    println(ch.isOpen.toString() + " " + lock.isValid)
    attempt("closed read") { ch.read(ByteBuffer.allocate(1)) }
    val ro = FileChannel.open(f)
    attempt("write read-only") { ro.write(ByteBuffer.allocate(1)) }
    ro.close()
    val fis = java.io.FileInputStream(f.toFile())
    val fc = fis.channel
    println(fc.size().toString() + " " + (fis.channel === fc))
    fis.close()
    println(fc.isOpen)
    val sbc = Files.newByteChannel(f)
    val bb = ByteBuffer.allocate(10)
    println(sbc.read(bb).toString() + " " + sbc.read(bb))
    sbc.close()
}

fun main() {
    pathAlgebra()
    base = Files.createTempDirectory("kcfiles").toRealPath()
    try {
        readWrite()
        dirs()
        copyMove()
        attributes()
        channels()
    } finally {
        val all = Files.walk(base).collect(Collectors.toList())
        Collections.reverse(all)
        for (p in all) Files.delete(p)
    }
    println("cleaned " + Files.exists(base))
}

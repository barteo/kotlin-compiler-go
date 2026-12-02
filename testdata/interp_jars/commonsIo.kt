// JARS: commons-io-2.15.1.jar
import org.apache.commons.io.FileUtils
import org.apache.commons.io.FilenameUtils
import org.apache.commons.io.IOUtils
import org.apache.commons.io.LineIterator
import org.apache.commons.io.file.PathUtils
import org.apache.commons.io.filefilter.SuffixFileFilter
import org.apache.commons.io.filefilter.TrueFileFilter
import org.apache.commons.io.input.BOMInputStream
import org.apache.commons.io.output.ByteArrayOutputStream
import java.io.ByteArrayInputStream
import java.io.File
import java.io.StringReader
import java.nio.charset.StandardCharsets
import java.nio.file.Files

fun main() {
    // IOUtils.
    val data = "alpha\nbeta\r\ngamma"
    println(IOUtils.toString(ByteArrayInputStream(data.toByteArray()), StandardCharsets.UTF_8).length)
    println(IOUtils.readLines(StringReader(data)))
    println(IOUtils.toByteArray(ByteArrayInputStream(byteArrayOf(1, 2, 3))).toList())
    val out = ByteArrayOutputStream()
    println(IOUtils.copy(ByteArrayInputStream("copy me".toByteArray()), out).toString() + " " + out.toString(StandardCharsets.UTF_8))
    println(IOUtils.contentEquals(StringReader("x"), StringReader("x")).toString() + " " + IOUtils.toString(IOUtils.toInputStream("héllo", StandardCharsets.UTF_8), StandardCharsets.UTF_8))
    val it = IOUtils.lineIterator(StringReader("one\ntwo\nthree"))
    val got = ArrayList<String>()
    while (it.hasNext()) got.add(it.next())
    println(got)
    val bom = BOMInputStream.builder().setInputStream(ByteArrayInputStream(byteArrayOf(0xEF.toByte(), 0xBB.toByte(), 0xBF.toByte(), 'h'.code.toByte(), 'i'.code.toByte()))).get()
    println(bom.hasBOM().toString() + " " + IOUtils.toString(bom, StandardCharsets.UTF_8))

    // FilenameUtils.
    println(FilenameUtils.getExtension("dir/file.tar.gz") + " " + FilenameUtils.getBaseName("dir/file.tar.gz") + " " + FilenameUtils.getName("/a/b/c.txt"))
    println(FilenameUtils.normalize("/a/b/../c/./d.txt") + " " + FilenameUtils.normalize("../x") + " " + FilenameUtils.concat("/a/b", "c/d"))
    println(FilenameUtils.wildcardMatch("Report.TXT", "*.txt").toString() + " " + FilenameUtils.wildcardMatch("Report.txt", "*.txt") + " " + FilenameUtils.wildcardMatch("ab", "a?"))
    println(FilenameUtils.removeExtension("x/y.kt") + " " + FilenameUtils.getFullPath("/p/q/r.txt") + " " + FilenameUtils.separatorsToUnix("a\\b\\c"))

    // FileUtils and PathUtils in a temporary directory.
    val tmp = Files.createTempDirectory("kcio").toFile()
    try {
        val src = File(tmp, "src")
        FileUtils.writeStringToFile(File(src, "a.txt"), "hello file", StandardCharsets.UTF_8)
        FileUtils.writeLines(File(src, "sub/b.txt"), listOf("l1", "l2"))
        FileUtils.writeByteArrayToFile(File(src, "sub/c.bin"), ByteArray(1500))
        println(FileUtils.readFileToString(File(src, "a.txt"), StandardCharsets.UTF_8))
        println(FileUtils.readLines(File(src, "sub/b.txt"), StandardCharsets.UTF_8))
        println(FileUtils.sizeOf(src).toString() + " " + FileUtils.sizeOfDirectory(src) + " " + FileUtils.byteCountToDisplaySize(1500L) + " " + FileUtils.byteCountToDisplaySize(5L * 1024 * 1024))
        val listed = FileUtils.listFiles(src, arrayOf("txt"), true).map { it.relativeTo(tmp).path }.sorted()
        println(listed)
        val all = FileUtils.listFilesAndDirs(src, TrueFileFilter.INSTANCE, TrueFileFilter.INSTANCE).map { it.relativeTo(tmp).path }.sorted()
        println(all)
        println(FileUtils.listFiles(src, SuffixFileFilter(".bin"), TrueFileFilter.INSTANCE).map { it.name })
        val dst = File(tmp, "dst")
        FileUtils.copyDirectory(src, dst)
        println(FileUtils.contentEquals(File(src, "sub/c.bin"), File(dst, "sub/c.bin")).toString() + " " + File(dst, "sub/b.txt").exists())
        FileUtils.copyFile(File(src, "a.txt"), File(tmp, "a2.txt"))
        FileUtils.moveFile(File(tmp, "a2.txt"), File(tmp, "a3.txt"))
        println(File(tmp, "a2.txt").exists().toString() + " " + FileUtils.readFileToString(File(tmp, "a3.txt"), StandardCharsets.UTF_8))
        val li: LineIterator = FileUtils.lineIterator(File(src, "sub/b.txt"), "UTF-8")
        while (li.hasNext()) println("line " + li.nextLine())
        li.close()
        FileUtils.touch(File(tmp, "touched"))
        println(File(tmp, "touched").length())
        println(PathUtils.isEmptyDirectory(src.toPath()).toString() + " " + PathUtils.isDirectory(src.toPath()))
        val pdst = File(tmp, "pdst").toPath()
        PathUtils.copyDirectory(src.toPath(), pdst)
        println(Files.readString(pdst.resolve("a.txt")))
        PathUtils.deleteDirectory(pdst)
        println(Files.exists(pdst))
        FileUtils.deleteDirectory(dst)
        println(dst.exists())
        try {
            FileUtils.readFileToString(File(tmp, "missing"), StandardCharsets.UTF_8)
        } catch (e: java.io.IOException) {
            println(e.javaClass.name)
        }
    } finally {
        FileUtils.deleteDirectory(tmp)
    }
    println("cleaned " + tmp.exists())
}

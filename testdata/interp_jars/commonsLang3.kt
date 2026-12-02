// JARS: commons-lang3-3.14.0.jar
import org.apache.commons.lang3.ArrayUtils
import org.apache.commons.lang3.RandomStringUtils
import org.apache.commons.lang3.StringUtils
import org.apache.commons.lang3.Validate
import org.apache.commons.lang3.builder.EqualsBuilder
import org.apache.commons.lang3.builder.HashCodeBuilder
import org.apache.commons.lang3.builder.ToStringBuilder
import org.apache.commons.lang3.builder.ToStringStyle
import org.apache.commons.lang3.stream.Streams
import org.apache.commons.lang3.tuple.Pair
import org.apache.commons.lang3.tuple.Triple
import java.util.stream.Collectors

class Point(val x: Int, val y: Int, val label: String)

fun attempt(name: String, f: () -> Any?) {
    try {
        println("$name: ${f()}")
    } catch (e: Exception) {
        println("$name threw ${e.javaClass.name}: ${e.message}")
    }
}

fun main() {
    // StringUtils.
    println(StringUtils.join(arrayOf("a", "b", "c"), ", "))
    println(StringUtils.join(listOf(1, 2, 3), '-'))
    println(StringUtils.split("one  two three").joinToString("|"))
    println(StringUtils.split("a,b,,c", ',').joinToString("|"))
    println(StringUtils.splitPreserveAllTokens("a,b,,c", ',').joinToString("|"))
    println(StringUtils.abbreviate("The quick brown fox", 10))
    println(StringUtils.capitalize("kotlin") + " " + StringUtils.uncapitalize("Kotlin") + " " + StringUtils.swapCase("AbC"))
    println("[" + StringUtils.leftPad("7", 3, '0') + "][" + StringUtils.rightPad("ab", 5) + "][" + StringUtils.center("x", 5, '*') + "]")
    println(listOf(StringUtils.isBlank("  "), StringUtils.isEmpty(""), StringUtils.isNotBlank(" x "), StringUtils.isNumeric("123"), StringUtils.isAlpha("ab1")))
    println(StringUtils.difference("abcde", "abxyz") + " " + StringUtils.indexOfDifference("abcde", "abxyz"))
    println(StringUtils.reverse("stressed") + " " + StringUtils.repeat("ab", 3) + " " + StringUtils.repeat("x", ",", 3))
    println(StringUtils.countMatches("banana", "an").toString() + " " + StringUtils.substringBetween("a[b]c", "[", "]") + " " + StringUtils.substringAfterLast("a.b.c", "."))
    println(StringUtils.defaultIfBlank(" ", "dflt") + " " + StringUtils.trimToNull("  ") + " " + StringUtils.strip("xxhixx", "x"))
    println(StringUtils.getLevenshteinDistance("kitten", "sitting").toString() + " " + StringUtils.wrap("q", "'") + " " + StringUtils.removeEnd("file.txt", ".txt"))
    println(StringUtils.replaceEach("the cat sat", arrayOf("cat", "sat"), arrayOf("dog", "ran")))
    println(StringUtils.containsIgnoreCase("Hello", "LL").toString() + " " + StringUtils.startsWithAny("kotlin", "ja", "ko") + " " + StringUtils.normalizeSpace("  a   b  "))

    // ArrayUtils.
    val joined = ArrayUtils.addAll(intArrayOf(1, 2), 3, 4)
    println(joined.contentToString())
    val r = intArrayOf(1, 2, 3)
    ArrayUtils.reverse(r)
    println(r.contentToString() + " " + ArrayUtils.indexOf(r, 2) + " " + ArrayUtils.contains(r, 5))
    println(ArrayUtils.toObject(intArrayOf(5, 6)).contentToString() + " " + ArrayUtils.toPrimitive(arrayOf<Int>(7, 8) as Array<Int>).contentToString())
    println(ArrayUtils.remove(intArrayOf(1, 2, 3), 1).contentToString() + " " + ArrayUtils.isEmpty(IntArray(0)) + " " + ArrayUtils.subarray(arrayOf("a", "b", "c", "d"), 1, 3).contentToString())
    println(ArrayUtils.toString(arrayOf("x", null)) + " " + ArrayUtils.nullToEmpty(null as Array<String>?).size)

    // Builders.
    val p = Point(1, 2, "p")
    println(ToStringBuilder(p, ToStringStyle.SHORT_PREFIX_STYLE).append("x", p.x).append("y", p.y).append("label", p.label).toString())
    println(ToStringBuilder(p, ToStringStyle.JSON_STYLE).append("x", p.x).append("label", p.label).toString())
    println(ToStringBuilder.reflectionToString(p, ToStringStyle.SHORT_PREFIX_STYLE))
    println(EqualsBuilder().append(1, 1).append("a", "a").isEquals.toString() + " " + EqualsBuilder.reflectionEquals(Point(1, 2, "p"), Point(1, 2, "p")) + " " + EqualsBuilder.reflectionEquals(p, Point(1, 3, "p")))
    println(HashCodeBuilder(17, 37).append(1).append("a").toHashCode().toString() + " " + (HashCodeBuilder.reflectionHashCode(p) == HashCodeBuilder.reflectionHashCode(Point(1, 2, "p"))))

    // Validate.
    attempt("notBlank") { Validate.notBlank("  ", "name must be set") }
    attempt("isTrue") { Validate.isTrue(1 > 2, "value %d too small", 1) }
    attempt("inclusiveBetween") { Validate.inclusiveBetween(1L, 5L, 7L) }
    attempt("notEmpty") { Validate.notEmpty(listOf<Int>()) }
    attempt("validIndex") { Validate.validIndex(arrayOf(1), 3) }
    attempt("ok") { Validate.notNull("x") }

    // Pair and Triple.
    val pair = Pair.of("k", 1)
    println("$pair ${pair.left} ${pair.right} ${pair == Pair.of("k", 1)} ${pair.toString("%s->%s")}")
    val tr = Triple.of(1, "two", 3.0)
    println("$tr ${tr.middle} ${tr.compareTo(Triple.of(1, "two", 4.0))}")

    // RandomStringUtils: only lengths and character classes.
    val rs = RandomStringUtils.randomAlphanumeric(12)
    println("${rs.length} ${StringUtils.isAlphanumeric(rs)} ${RandomStringUtils.randomNumeric(5).all { it.isDigit() }}")

    // Streams.
    println(Streams.of(listOf("a", "bb", "ccc")).filter { it.length > 1 }.map { it.uppercase() }.collect(Collectors.toList()))
    println(Streams.failableStream(listOf(1, 2, 3)).map { it * 2 }.collect(Collectors.toList()))
    println(Streams.nonNull("x", null, "y").collect(Collectors.joining()))
}

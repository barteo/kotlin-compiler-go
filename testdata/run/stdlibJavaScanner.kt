import java.io.ByteArrayInputStream
import java.io.StringReader
import java.util.InputMismatchException
import java.util.NoSuchElementException
import java.util.Scanner
import java.util.regex.Pattern

fun main() {
    val s = Scanner("12 abc 3.5 true\n  7,000 -42 +5 x\nlast line here\n")
    println(s.hasNextInt()); println(s.nextInt())
    println(s.hasNextInt()); println(s.next())
    println(s.hasNextDouble()); println(s.nextDouble())
    println(s.nextBoolean())
    println("[" + s.nextLine() + "]")
    println(s.nextInt()); println(s.nextLong()); println(s.nextShort())
    try { s.nextInt() } catch (e: InputMismatchException) { println("mismatch " + e.message) }
    println(s.next())
    println("[" + s.nextLine() + "]")
    println(s.nextLine())
    println(s.hasNextLine()); println(s.hasNext())
    try { s.next() } catch (e: NoSuchElementException) { println("nse " + e.message) }
    try { s.nextLine() } catch (e: NoSuchElementException) { println("nse " + e.message) }
    s.close()
    try { s.hasNext() } catch (e: IllegalStateException) { println(e.message) }

    val c = Scanner("a,b,,c").useDelimiter(",")
    while (c.hasNext()) println("<" + c.next() + ">")
    println(c.delimiter())

    val big = Scanner("99999999999 ff 1e3 0x1.8p1 NaN -Infinity 123456789012345678901234567890 1.25 TRUE")
    println(big.hasNextInt()); println(big.hasNextLong()); println(big.nextLong())
    println(big.hasNextInt()); println(big.hasNextInt(16)); println(big.nextInt(16))
    println(big.nextDouble()); println(big.nextDouble()); println(big.nextDouble()); println(big.nextFloat())
    println(big.nextBigInteger()); println(big.nextBigDecimal()); println(big.nextBoolean())
    try { Scanner("99999999999").nextInt() } catch (e: InputMismatchException) { println(e.message) }
    try { Scanner("zz").nextInt(16) } catch (e: InputMismatchException) { println("im " + e.message) }

    val r = Scanner("key=value; other=thing\nnext line")
    println(r.findInLine("(\\w+)=(\\w+)"))
    val m = r.match(); println(m.group(1) + " " + m.group(2) + " " + m.groupCount())
    println(r.findInLine("nope"))
    println(r.findInLine("o\\w+"))
    println(r.nextLine())
    println(r.findWithinHorizon("l\\w+", 0))
    println(r.findWithinHorizon("z", 3))

    val sk = Scanner("   hello world")
    sk.skip("\\s*"); println(sk.next())
    try { sk.skip("x") } catch (e: NoSuchElementException) { println("skip failed") }
    println(sk.hasNext("w.*")); println(sk.hasNext(Pattern.compile("x"))); println(sk.next(Pattern.compile("wor..")))

    val st = Scanner(ByteArrayInputStream("1 2 3\n4 5".toByteArray()))
    var sum = 0
    while (st.hasNextInt()) sum += st.nextInt()
    println(sum)
    println(Scanner(StringReader("x y z")).tokens().toList())
    println(Scanner("a1b22c333").findAll("\\d+").map { it.group() }.toList())
    val rad = Scanner("101 777").useRadix(2)
    println(rad.radix()); println(rad.nextInt()); println(rad.hasNextInt()); println(rad.nextInt(8))
    val tc = Scanner("one two")
    println(tc.next()); println(tc.match().group())
    println(Scanner("line1\r\nline2\rline3").let { it.nextLine() + "|" + it.nextLine() + "|" + it.nextLine() })
    val lm = Scanner("  a\nb")
    println(lm.next()); println("[" + lm.nextLine() + "]"); println(lm.nextLine())
    val e = Scanner("")
    println(e.hasNext()); println(e.hasNextLine())
    val long = StringBuilder(); for (i in 1..3000) long.append(i).append(' ')
    val ls = Scanner(StringReader(long.toString())); var tot = 0L; while (ls.hasNextLong()) tot += ls.nextLong(); println(tot)
    val us = Scanner("héllo wörld ☃ 𝄞x")
    while (us.hasNext()) println(us.next())
}

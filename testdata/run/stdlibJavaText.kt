import java.math.BigDecimal
import java.math.BigInteger
import java.math.RoundingMode
import java.text.*
import java.util.*

class Money(val amount: Int) : Formattable {
    override fun formatTo(f: Formatter, flags: Int, width: Int, precision: Int) {
        val s = (if (flags and FormattableFlags.ALTERNATE != 0) "#" else "") + "M" + amount
        val t = if (flags and FormattableFlags.UPPERCASE != 0) s.uppercase() else s
        val padded = if (width > t.length) {
            if (flags and FormattableFlags.LEFT_JUSTIFY != 0) t.padEnd(width) else t.padStart(width)
        } else t
        f.format("%s", padded)
        f.out().append("|p=$precision")
    }
}

fun tryIt(what: String, f: () -> Any?) {
    try { println("$what: ${f()}") } catch (e: Exception) { println("$what: ${e.javaClass.name}: ${e.message}") }
}

fun main() {
    Locale.setDefault(Locale.US)
    val nf = NumberFormat.getInstance()
    println(nf.format(1234567.891))
    println(nf.format(-0.0001))
    println(nf.format(0.5) + " " + nf.format(1.5) + " " + nf.format(2.5))
    println(nf.format(1234L) + " " + nf.format(Long.MIN_VALUE))
    println(nf.format(Double.NaN) + " " + nf.format(Double.POSITIVE_INFINITY) + " " + nf.format(Double.NEGATIVE_INFINITY))
    println(nf.format(BigDecimal("12345.67895")) + " " + nf.format(BigInteger("123456789012345678901234567890")))
    println(NumberFormat.getIntegerInstance().format(2.5) + " " + NumberFormat.getIntegerInstance().format(3.5))
    println(NumberFormat.getPercentInstance().format(0.256))
    println(NumberFormat.getCurrencyInstance().format(-1234.5))
    println(NumberFormat.getCurrencyInstance(Locale.JAPAN).format(1234.5))
    println(NumberFormat.getInstance(Locale.GERMANY).format(1234567.891))
    println(NumberFormat.getCurrencyInstance(Locale.GERMANY).format(1234.5))
    println(NumberFormat.getPercentInstance(Locale.FRANCE).format(0.5))
    for (p in listOf("#,##0.00", "0.###E0", "00.###E0", "##0.#####E0", "000000", "#.##%", "¤#,##0.00;(¤#,##0.00)",
            "'#'#", "0.0##", "###.###", "#,##,###", ".00", "0.00 'per' unit", "#‰")) {
        val df = DecimalFormat(p)
        println("$p -> ${df.toPattern()} | ${df.format(1234.5678)} | ${df.format(-0.012345)} | ${df.format(0)} | ${df.format(123456789L)}")
    }
    for (p in listOf("#.#.#", "0#", "#,", "0.0E", "''abc''")) tryIt("pattern '$p'") { DecimalFormat(p).toPattern() }
    val df = DecimalFormat("#,##0.00")
    println("${df.maximumFractionDigits} ${df.minimumFractionDigits} ${df.maximumIntegerDigits} ${df.minimumIntegerDigits} ${df.groupingSize} ${df.isGroupingUsed}")
    df.roundingMode = RoundingMode.HALF_UP
    println(df.format(0.125) + " " + df.format(0.135) + " " + df.roundingMode)
    df.roundingMode = RoundingMode.UNNECESSARY
    tryIt("unnecessary") { df.format(0.125) }
    df.roundingMode = RoundingMode.CEILING
    println(df.format(-1.001) + " " + df.format(1.001))
    df.positivePrefix = "+"
    df.negativeSuffix = "-"
    println(df.format(12.0) + " " + df.format(-12.0) + " " + df.toPattern())
    df.multiplier = 100
    df.isDecimalSeparatorAlwaysShown = true
    println(df.format(1.5) + " " + df.toPattern())
    val p = DecimalFormat("#,##0.###")
    for (s in listOf("1,234.5", "-0", "12abc", "abc", "1E3", "-1,234,567,890,123,456,789", "0.1", "1.0", "∞")) {
        val pos = ParsePosition(0)
        val v = p.parse(s, pos)
        println("parse '$s' -> $v ${v?.javaClass?.simpleName} idx=${pos.index} err=${pos.errorIndex}")
    }
    tryIt("parse bad") { p.parse("x1") }
    p.isParseBigDecimal = true
    println(p.parse("1,234.50").let { "$it ${it.javaClass.simpleName}" })
    println(NumberFormat.getPercentInstance().parse("25%"))
    println(NumberFormat.getIntegerInstance().parse("12.7"))
    val sb = StringBuffer("x=")
    val fp = FieldPosition(NumberFormat.INTEGER_FIELD)
    DecimalFormat("#,##0.00").format(1234.5, sb, fp)
    println("$sb ${fp.beginIndex} ${fp.endIndex}")
    val fp2 = FieldPosition(NumberFormat.FRACTION_FIELD)
    DecimalFormat("#,##0.00").format(1234.5, StringBuffer(), fp2)
    println("${fp2.beginIndex} ${fp2.endIndex}")
    val sym = DecimalFormatSymbols(Locale.GERMANY)
    println("${sym.decimalSeparator} ${sym.groupingSeparator} ${sym.currencySymbol} ${sym.internationalCurrencySymbol} ${sym.infinity} ${sym.naN} ${sym.exponentSeparator}")
    sym.decimalSeparator = '_'
    println(DecimalFormat("#,##0.00", sym).format(1234.5) + " " + DecimalFormat("#,##0.00", sym).toLocalizedPattern())
    println(DecimalFormat("#,##0.00") == DecimalFormat("#,##0.00"))
    println(DecimalFormat("#,##0.00").hashCode() == DecimalFormat("#,##0.00").hashCode())
    val c = df.clone() as DecimalFormat
    c.maximumFractionDigits = 4
    println("${df.maximumFractionDigits} ${c.maximumFractionDigits}")
    val cur = Currency.getInstance("EUR")
    println("$cur ${cur.symbol} ${cur.defaultFractionDigits} ${cur.currencyCode} ${Currency.getInstance(Locale.US).symbol} ${cur === Currency.getInstance("EUR")}")

    // ChoiceFormat
    val cf = ChoiceFormat("0#no files|1#one file|1<{0,number,integer} files")
    println(cf.toPattern())
    for (n in listOf(-1.0, 0.0, 1.0, 1.5, 2.0, 100.0)) println("$n -> ${cf.format(n)}")
    val cf2 = ChoiceFormat(doubleArrayOf(0.0, 1.0, 2.0), arrayOf("zero", "one", "many"))
    println(cf2.toPattern() + " " + cf2.format(5L) + " " + cf2.parse("one", ParsePosition(0)) + " " + cf2.limits.toList() + " " + cf2.formats.toList())
    println(ChoiceFormat.nextDouble(1.0).toString() + " " + ChoiceFormat.previousDouble(1.0))
    tryIt("choice bad") { ChoiceFormat("#a") }

    // MessageFormat
    println(MessageFormat.format("Hello {0}, you have {1} messages; {1,number,#.#} {2}", "Ann", 1234, null))
    val mf = MessageFormat("There {0,choice,0#are no files|1#is one file|1<are {0,number,integer} files} on {1}.")
    for (n in listOf(0, 1, 1273)) println(mf.format(arrayOf<Any>(n, "disk")))
    println(mf.toPattern())
    println(MessageFormat("'{'quoted'}' it''s {0} {1,number,percent} {2,number,currency} {3,number,integer} {5}").format(arrayOf<Any>(1.5, 0.25, 3.0, 4.6)))
    val mf2 = MessageFormat("{1} and {0,number} ''{2}''")
    println(mf2.toPattern() + " " + mf2.formats.size + " " + mf2.formatsByArgumentIndex.size)
    println(mf2.parse("x and 3.5 'z'").toList())
    tryIt("mf parse bad") { mf2.parse("nope") }
    tryIt("mf bad arg") { MessageFormat("{x}") }
    tryIt("mf bad type") { MessageFormat("{0,foo}") }
    tryIt("mf unmatched") { MessageFormat("{0") }
    println(MessageFormat("{0,date,yyyy-MM-dd} {0,time,HH:mm}").also { it.formats.forEach { f -> (f as SimpleDateFormat).timeZone = TimeZone.getTimeZone("UTC") } }.format(arrayOf(Date(86400000L * 365))))
    println(MessageFormat("{0,date} {0,date,short} {0,time,long} {0,date,yyyy}").toPattern())
    mf2.setFormatByArgumentIndex(0, DecimalFormat("0.00"))
    println(mf2.format(arrayOf<Any>(2, "b", "c")) + " " + mf2.toPattern())
    println(MessageFormat("a{0}b") == MessageFormat("a{0}b"))

    // Formatter
    val f = Formatter()
    f.format("%d-%s", 1, "a").format("|%5.1f|", 3.14159)
    println(f.toString() + " " + f.locale())
    val sb2 = StringBuilder("pre:")
    Formatter(sb2).use { it.format("%08.3f %x %S", -3.5, 255, "hi") }
    println(sb2)
    f.close()
    tryIt("closed") { f.format("x") }
    tryIt("closed out") { f.out() }
    println(f.ioException())
    println(String.format("[%s] [%-8s] [%10S] [%#s] [%.2s]", Money(5), Money(6), Money(7), Money(8), Money(9)))
    tryIt("q") { String.format("%q", 1) }
    tryIt("dup") { String.format("%--5d", 1) }
    tryIt("missing") { String.format("%s %s", 1) }
    tryIt("width") { String.format("%-d", 1) }
    tryIt("conv") { String.format("%d", "x") }
    tryIt("prec") { String.format("%.2d", 1) }
    tryIt("hashflag") { String.format("%#s", "x") }
    tryIt("mismatch") { String.format("%+s", "x") }
    try { String.format("%s %s", 1) } catch (e: MissingFormatArgumentException) { println(e.formatSpecifier) }
    try { String.format("%q", 1) } catch (e: UnknownFormatConversionException) { println(e.conversion) }
    try { String.format("%d", "x") } catch (e: IllegalFormatConversionException) { println("${e.conversion} ${e.argumentClass}") }
    try { String.format("%.2d", 1) } catch (e: IllegalFormatPrecisionException) { println(e.precision) }
}

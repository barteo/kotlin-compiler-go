import java.text.SimpleDateFormat
import java.text.DateFormat
import java.text.ParsePosition
import java.util.*

// Prints its arguments as a List's toString would, without the stdlib.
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

fun main() {
    val utc = TimeZone.getTimeZone("UTC")
    val prague = TimeZone.getTimeZone("Europe/Prague")
    val ny = TimeZone.getTimeZone("America/New_York")
    show(utc.id, prague.id, ny.id, TimeZone.getTimeZone("GMT+2").id, TimeZone.getTimeZone("Nope").id)
    show(prague.rawOffset, prague.dstSavings, prague.useDaylightTime(), ny.getOffset(1700000000000L))
    show(utc.getDisplayName(false, TimeZone.LONG), prague.getDisplayName(false, TimeZone.SHORT), ny.getDisplayName(true, TimeZone.LONG))
    val d = Date(1700000000000L)
    for (tz in arrayOf(utc, prague, ny)) {
        val f = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSSXXX EEE EEEE MMM MMMM d D w W F u a h K k z zzzz Z X G yy", Locale.US)
        f.timeZone = tz
        println(f.format(d))
        val c = Calendar.getInstance(tz, Locale.US)
        c.time = d
        show(c.get(Calendar.YEAR), c.get(Calendar.MONTH), c.get(Calendar.DAY_OF_MONTH), c.get(Calendar.HOUR_OF_DAY),
            c.get(Calendar.DAY_OF_WEEK), c.get(Calendar.WEEK_OF_YEAR), c.get(Calendar.ZONE_OFFSET), c.get(Calendar.DST_OFFSET),
            c.getActualMaximum(Calendar.DAY_OF_MONTH), c.getActualMaximum(Calendar.WEEK_OF_YEAR))
        c.add(Calendar.MONTH, 3); c.add(Calendar.DAY_OF_MONTH, 20); c.add(Calendar.HOUR, 5)
        println(c.timeInMillis)
        c.roll(Calendar.MONTH, 11); c.roll(Calendar.DAY_OF_MONTH, -40)
        println(c.timeInMillis)
        c.set(2024, Calendar.FEBRUARY, 29, 13, 45, 7)
        println(c.timeInMillis)
        c.set(Calendar.DAY_OF_WEEK, Calendar.MONDAY)
        println(c.timeInMillis)
    }
    val gc = GregorianCalendar(2021, 0, 1)
    gc.timeZone = utc
    show(gc.get(Calendar.WEEK_OF_YEAR), gc.weekYear, gc.weeksInWeekYear, gc.isLeapYear(2000), gc.isLeapYear(1900))
    val p = SimpleDateFormat("yyyy-MM-dd HH:mm:ss Z", Locale.US)
    println(p.parse("2023-03-26 02:30:00 +0100").time)
    val q = SimpleDateFormat("dd/MM/yy", Locale.US); q.timeZone = utc
    println(q.parse("05/07/45").time)
    println(q.parse("05/07/12").time)
    val r = SimpleDateFormat("MMM d, yyyy h:mm a z", Locale.US)
    println(r.parse("Jan 5, 2020 3:04 PM PST").time)
    println(r.parse("Jul 5, 2020 3:04 PM UTC").time)
    val pp = ParsePosition(0)
    val compact = SimpleDateFormat("yyyyMMddHHmm", Locale.US)
    compact.timeZone = utc
    show(compact.parse("202001021304", pp).time, pp.index)
    val strict = SimpleDateFormat("yyyy-MM-dd", Locale.US); strict.isLenient = false
    try { strict.parse("2023-02-30") } catch (e: java.text.ParseException) { println("${e.message} ${e.errorOffset}") }
    try { SimpleDateFormat("yyyy-qq") } catch (e: IllegalArgumentException) { println(e.message) }
    val lenient = SimpleDateFormat("yyyy-MM-dd", Locale.US)
    lenient.isLenient = true
    lenient.timeZone = utc
    println(lenient.parse("2023-02-30").time)
    val sql = java.sql.Timestamp.valueOf("2021-03-04 05:06:07.123456")
    show(sql.nanos, java.sql.Date.valueOf("2020-01-02").toString(), java.sql.Time.valueOf("10:11:12").toString())
    println(sql)
    val medium = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.MEDIUM, Locale.US)
    medium.timeZone = utc
    println(medium.format(d))
    val full = DateFormat.getDateInstance(DateFormat.FULL, Locale.US)
    full.timeZone = utc
    println(full.format(d))
    val long = DateFormat.getTimeInstance(DateFormat.LONG, Locale.US)
    long.timeZone = prague
    println(long.format(d))
    show(d.equals(Date(1700000000000L)), d.hashCode(), d.compareTo(Date(0)), Date(0).before(d))
}

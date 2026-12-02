import java.time.*
import java.time.format.*
import java.time.temporal.*

fun attempt(name: String, f: () -> Any?) {
    try {
        println(name + ": " + f())
    } catch (e: Exception) {
        println(name + ": threw " + e)
    }
}

fun main() {
    val d = LocalDate.of(2024, 2, 29)
    attempt("date") { d }
    attempt("plusYears") { d.plusYears(1) }
    attempt("plusMonths") { d.plusMonths(1) }
    attempt("minusDays") { d.minusDays(60) }
    attempt("dow") { d.getDayOfWeek() }
    attempt("doy") { d.getDayOfYear() }
    attempt("epochDay") { d.toEpochDay() }
    attempt("leap") { d.isLeapYear() }
    attempt("lengthOfMonth") { d.lengthOfMonth() }
    attempt("withDayOfMonth") { d.withDayOfMonth(1) }
    attempt("bad date") { LocalDate.of(2023, 2, 29) }
    attempt("bad month") { LocalDate.of(2023, 13, 1) }
    attempt("feb30") { LocalDate.of(2024, 2, 30) }
    attempt("parse date") { LocalDate.parse("2021-07-04") }
    attempt("parse bad") { LocalDate.parse("2021-7-04") }
    attempt("parse trailing") { LocalDate.parse("2021-07-04x") }
    attempt("parse invalid") { LocalDate.parse("2021-02-30") }
    attempt("until") { LocalDate.of(2020, 1, 15).until(d) }
    attempt("until days") { LocalDate.of(2020, 1, 15).until(d, ChronoUnit.DAYS) }
    attempt("between months") { ChronoUnit.MONTHS.between(LocalDate.of(2020, 1, 31), d) }
    attempt("adjust lastDay") { d.with(TemporalAdjusters.lastDayOfYear()) }
    attempt("adjust nextMonday") { d.with(TemporalAdjusters.next(DayOfWeek.MONDAY)) }
    attempt("get field") { d.get(ChronoField.ALIGNED_WEEK_OF_YEAR) }
    attempt("range") { d.range(ChronoField.DAY_OF_MONTH) }
    attempt("unsupported") { d.get(ChronoField.HOUR_OF_DAY) }
    attempt("big year") { LocalDate.of(12345, 1, 1) }
    attempt("neg year") { LocalDate.of(-5, 1, 1) }

    val t = LocalTime.of(13, 5, 7, 120_000_000)
    attempt("time") { t }
    attempt("time min") { LocalTime.of(9, 0) }
    attempt("time nano") { LocalTime.of(9, 0, 0, 1) }
    attempt("plusHours") { t.plusHours(15) }
    attempt("truncated") { t.truncatedTo(ChronoUnit.MINUTES) }
    attempt("bad hour") { LocalTime.of(24, 0) }
    attempt("toSecondOfDay") { t.toSecondOfDay() }
    attempt("parse time") { LocalTime.parse("23:59:59.999") }

    val dt = LocalDateTime.of(d, t)
    attempt("datetime") { dt }
    attempt("plusSeconds") { dt.plusSeconds(100_000) }
    attempt("compare") { dt.compareTo(LocalDateTime.of(2024, 3, 1, 0, 0)) }
    attempt("isBefore") { dt.isBefore(LocalDateTime.of(2024, 3, 1, 0, 0)) }
    attempt("parse dt") { LocalDateTime.parse("2007-12-03T10:15:30") }
    attempt("until hours") { dt.until(LocalDateTime.of(2024, 3, 2, 0, 0), ChronoUnit.HOURS) }

    val z = ZoneId.of("Europe/Warsaw")
    attempt("zone") { z }
    attempt("zdt") { ZonedDateTime.of(dt, z) }
    attempt("gap") { ZonedDateTime.of(LocalDateTime.of(2024, 3, 31, 2, 30), z) }
    attempt("overlap") { ZonedDateTime.of(LocalDateTime.of(2024, 10, 27, 2, 30), z) }
    attempt("overlap later") { ZonedDateTime.of(LocalDateTime.of(2024, 10, 27, 2, 30), z).withLaterOffsetAtOverlap() }
    attempt("zdt plusDays across DST") { ZonedDateTime.of(LocalDateTime.of(2024, 3, 30, 12, 0), z).plusDays(1) }
    attempt("zdt plusHours across DST") { ZonedDateTime.of(LocalDateTime.of(2024, 3, 30, 12, 0), z).plusHours(24) }
    attempt("sameInstant") { ZonedDateTime.of(dt, z).withZoneSameInstant(ZoneId.of("America/New_York")) }
    attempt("parse zdt") { ZonedDateTime.parse("2024-06-01T10:00+02:00[Europe/Paris]") }
    attempt("bad zone") { ZoneId.of("Mars/Base") }
    attempt("bad zone fmt") { ZoneId.of("!x") }
    attempt("offset") { ZoneOffset.ofHoursMinutes(5, 30) }
    attempt("offset id") { ZoneOffset.of("-08:00") }
    attempt("offset bad") { ZoneOffset.ofHours(19) }
    attempt("UTC") { ZoneOffset.UTC }
    attempt("zone of offset") { ZoneId.of("UTC+01:00") }
    attempt("zone normalized") { ZoneId.of("UTC+01:00").normalized() }
    attempt("odt") { OffsetDateTime.of(dt, ZoneOffset.ofHours(-3)) }
    attempt("odt instant") { OffsetDateTime.of(dt, ZoneOffset.ofHours(-3)).toInstant() }
    attempt("otime") { OffsetTime.of(t, ZoneOffset.ofHours(2)) }

    val i = Instant.ofEpochSecond(1_700_000_000L, 5)
    attempt("instant") { i }
    attempt("instant millis") { Instant.ofEpochMilli(-1) }
    attempt("instant epoch") { Instant.EPOCH }
    attempt("instant plus") { i.plus(Duration.ofDays(400)) }
    attempt("instant atZone") { i.atZone(ZoneId.of("Asia/Tokyo")) }
    attempt("instant parse") { Instant.parse("2020-01-01T00:00:00.5Z") }
    attempt("instant toEpochMilli") { i.toEpochMilli() }
    attempt("instant truncated") { Instant.ofEpochSecond(100, 123456789).truncatedTo(ChronoUnit.MILLIS) }
    attempt("instant unsupported") { i.plus(1, ChronoUnit.MONTHS) }
    attempt("instant max") { Instant.MAX }

    attempt("duration") { Duration.ofSeconds(3725, 5_000_000) }
    attempt("duration neg") { Duration.ofMillis(-1500) }
    attempt("duration zero") { Duration.ZERO }
    attempt("duration days") { Duration.ofDays(2).plusMinutes(3) }
    attempt("duration parse") { Duration.parse("PT1H30M") }
    attempt("duration parse2") { Duration.parse("-P2DT3.5S") }
    attempt("duration parse bad") { Duration.parse("1H") }
    attempt("duration between") { Duration.between(LocalTime.of(10, 0), LocalTime.of(8, 30)) }
    attempt("duration toMinutes") { Duration.ofSeconds(3725).toMinutes() }
    attempt("duration parts") { Duration.ofSeconds(3725).toMinutesPart() }
    attempt("duration multiplied") { Duration.ofMillis(1500).multipliedBy(3) }
    attempt("duration divided") { Duration.ofSeconds(10).dividedBy(3) }
    attempt("duration dividedBy dur") { Duration.ofSeconds(10).dividedBy(Duration.ofSeconds(3)) }
    attempt("duration compare") { Duration.ofSeconds(1).compareTo(Duration.ofMillis(1000)) }

    attempt("period") { Period.of(1, 14, -3) }
    attempt("period normalized") { Period.of(1, 14, -3).normalized() }
    attempt("period zero") { Period.ZERO }
    attempt("period parse") { Period.parse("P2Y3W") }
    attempt("period between") { Period.between(LocalDate.of(2000, 1, 31), LocalDate.of(2001, 3, 1)) }
    attempt("period plus date") { d.plus(Period.ofMonths(1)) }

    attempt("year") { Year.of(2024).isLeap() }
    attempt("yearmonth") { YearMonth.of(2023, 2).lengthOfMonth() }
    attempt("yearmonth atEnd") { YearMonth.of(2023, 2).atEndOfMonth() }
    attempt("yearmonth parse") { YearMonth.parse("2024-11") }
    attempt("monthday") { MonthDay.of(2, 29) }
    attempt("monthday valid") { MonthDay.of(2, 29).isValidYear(2023) }
    attempt("month") { Month.FEBRUARY.plus(11) }
    attempt("month length") { Month.FEBRUARY.length(true) }
    attempt("month name") { Month.MARCH.getDisplayName(TextStyle.SHORT, java.util.Locale.US) }
    attempt("dow plus") { DayOfWeek.SUNDAY.plus(1) }
    attempt("dow name") { DayOfWeek.WEDNESDAY.getDisplayName(TextStyle.FULL, java.util.Locale.US) }

    attempt("fmt iso") { DateTimeFormatter.ISO_LOCAL_DATE_TIME.format(dt) }
    attempt("fmt pattern") { DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm:ss.SSS").format(dt) }
    attempt("fmt text") { DateTimeFormatter.ofPattern("EEEE, MMMM d, uuuu h:mm a", java.util.Locale.US).format(dt) }
    attempt("fmt short") { DateTimeFormatter.ofPattern("EEE MMM yy", java.util.Locale.US).format(dt) }
    attempt("fmt zone") { DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm VV xxx", java.util.Locale.US).format(ZonedDateTime.of(dt, z)) }
    attempt("fmt offset X") { DateTimeFormatter.ofPattern("HH:mm X").format(OffsetDateTime.of(dt, ZoneOffset.UTC)) }
    attempt("fmt Z") { DateTimeFormatter.ofPattern("HH:mm Z").format(OffsetDateTime.of(dt, ZoneOffset.ofHoursMinutes(5, 30))) }
    attempt("fmt O") { DateTimeFormatter.ofPattern("HH:mm O").format(OffsetDateTime.of(dt, ZoneOffset.ofHoursMinutes(5, 30))) }
    attempt("fmt literal") { DateTimeFormatter.ofPattern("'Day' D 'of' yyyy, 'it''s' ''").format(d) }
    attempt("fmt optional") { DateTimeFormatter.ofPattern("yyyy-MM-dd[ HH:mm]").format(d) }
    attempt("fmt missing") { DateTimeFormatter.ofPattern("yyyy HH").format(d) }
    attempt("fmt iso instant") { DateTimeFormatter.ISO_INSTANT.format(i) }
    attempt("fmt withZone") { DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm").withZone(ZoneId.of("UTC")).format(i) }
    attempt("fmt rfc") { DateTimeFormatter.RFC_1123_DATE_TIME.format(ZonedDateTime.of(dt, z)) }
    attempt("fmt basic") { DateTimeFormatter.BASIC_ISO_DATE.format(d) }
    attempt("fmt toString") { DateTimeFormatter.ofPattern("yyyy-MM-dd") }
    attempt("fmt iso toString") { DateTimeFormatter.ISO_LOCAL_DATE }
    attempt("fmt bad letter") { DateTimeFormatter.ofPattern("yyyy-bb") }
    attempt("fmt too many") { DateTimeFormatter.ofPattern("HHH") }
    attempt("fmt reserved") { DateTimeFormatter.ofPattern("yyyy#") }
    attempt("dt format") { dt.format(DateTimeFormatter.ofPattern("yyyyMMddHHmmss")) }
    attempt("parse pattern") { LocalDate.parse("04/07/2021", DateTimeFormatter.ofPattern("dd/MM/yyyy")) }
    attempt("parse smart") { LocalDate.parse("31/04/2021", DateTimeFormatter.ofPattern("dd/MM/yyyy")) }
    attempt("parse adjacent") { LocalDateTime.parse("20210704123000", DateTimeFormatter.ofPattern("yyyyMMddHHmmss")) }
    attempt("parse text") { LocalDate.parse("Jul 4 2021", DateTimeFormatter.ofPattern("MMM d yyyy", java.util.Locale.US)) }
    attempt("parse ampm") { LocalTime.parse("3:15 PM", DateTimeFormatter.ofPattern("h:mm a", java.util.Locale.US)) }
    attempt("parse yy") { LocalDate.parse("01-02-99", DateTimeFormatter.ofPattern("dd-MM-yy")) }
    attempt("parse fails") { LocalDate.parse("2021/07/04", DateTimeFormatter.ofPattern("dd/MM/yyyy")) }
    attempt("parse odt") { OffsetDateTime.parse("2021-07-04T10:15:30+05:30") }
    attempt("parse to accessor") { DateTimeFormatter.ISO_LOCAL_DATE.parse("2021-07-04") }
    attempt("parse missing time") { LocalDateTime.parse("2021-07-04", DateTimeFormatter.ISO_LOCAL_DATE) }
    attempt("parse error index") {
        try {
            LocalDate.parse("2021-0x-04")
        } catch (e: DateTimeParseException) {
            "" + e.getErrorIndex() + " " + e.getParsedString()
        }
    }
    attempt("equals") { LocalDate.of(2024, 1, 1) == LocalDate.parse("2024-01-01") }
    attempt("hash") { LocalDate.of(2024, 1, 1).hashCode() }
    attempt("hash dt") { dt.hashCode() }
    attempt("hash dur") { Duration.ofSeconds(5, 7).hashCode() }
    attempt("set") { java.util.TreeSet(java.util.Arrays.asList(d, LocalDate.of(2000, 1, 1), LocalDate.of(2030, 1, 1))) }
    attempt("fixed clock") { LocalDateTime.now(Clock.fixed(i, ZoneOffset.UTC)) }
    attempt("clock offset") { Instant.now(Clock.offset(Clock.fixed(i, ZoneOffset.UTC), Duration.ofHours(1))) }
    attempt("from") { LocalDate.from(ZonedDateTime.of(dt, z)) }
    attempt("from bad") { LocalDate.from(LocalTime.NOON) }
    attempt("query") { dt.query(TemporalQueries.localDate()) }
    attempt("chrono units") { ChronoUnit.HOURS.getDuration() }
    attempt("field range") { ChronoField.DAY_OF_YEAR.range() }
    attempt("isSupported") { d.isSupported(ChronoUnit.HOURS) }
    attempt("date toString min") { LocalDate.MIN }
    attempt("date max") { LocalDate.MAX }
    attempt("datesUntil") { LocalDate.of(2024, 1, 30).datesUntil(LocalDate.of(2024, 2, 2)).count() }

    // The bridges to the older classes.
    attempt("Date.from") { java.util.Date.from(i).getTime() }
    attempt("Date.toInstant") { java.util.Date(-1500L).toInstant() }
    attempt("Date.from overflow") { java.util.Date.from(Instant.MAX) }
    attempt("sql Date toInstant") { java.sql.Date(0L).toInstant() }
    attempt("Timestamp.from") { java.sql.Timestamp.from(i).getNanos() }
    attempt("Timestamp toInstant") { java.sql.Timestamp.from(i).toInstant() }
    attempt("TimeZone of ZoneId") { java.util.TimeZone.getTimeZone(ZoneId.of("Europe/Paris")).getID() }
    attempt("TimeZone of offset") { java.util.TimeZone.getTimeZone(ZoneOffset.ofHours(3)).getID() }
    attempt("TimeZone of UTC") { java.util.TimeZone.getTimeZone(ZoneOffset.UTC).getID() }
    attempt("TimeZone toZoneId") { java.util.TimeZone.getTimeZone("PST").toZoneId() }
    attempt("TimeZone custom toZoneId") { java.util.TimeZone.getTimeZone("GMT+05:30").toZoneId() }
    attempt("Calendar from") {
        val c = java.util.GregorianCalendar.from(ZonedDateTime.of(dt, z))
        "" + c.get(java.util.Calendar.YEAR) + " " + c.get(java.util.Calendar.HOUR_OF_DAY) + " " + c.getFirstDayOfWeek() + " " + c.getTimeZone().getID()
    }
    attempt("Calendar toZonedDateTime") { java.util.GregorianCalendar.from(ZonedDateTime.of(dt, z)).toZonedDateTime() }
    attempt("Calendar toInstant") { java.util.GregorianCalendar.from(ZonedDateTime.of(dt, z)).toInstant() }
    attempt("FileTime.from") { java.nio.file.attribute.FileTime.from(i) }
    attempt("FileTime toInstant") { java.nio.file.attribute.FileTime.fromMillis(1234567L).toInstant() }
    attempt("TimeUnit convert") { java.util.concurrent.TimeUnit.MINUTES.convert(Duration.ofSeconds(-150)) }
    attempt("TimeUnit toChronoUnit") { java.util.concurrent.TimeUnit.HOURS.toChronoUnit() }
    attempt("TimeUnit of") { java.util.concurrent.TimeUnit.of(ChronoUnit.MICROS) }
    attempt("TimeUnit of weeks") { java.util.concurrent.TimeUnit.of(ChronoUnit.WEEKS) }
    attempt("sleep") { Thread.sleep(Duration.ofMillis(1)); "slept" }
}

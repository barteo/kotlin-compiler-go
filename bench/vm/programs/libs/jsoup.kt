// JARS: jsoup-1.15.3.jar
// Benchmark jsoup: parse a generated HTML page of <n> table rows with the
// pure-Java jsoup library, run CSS selectors over it and extract text. Args: [n] [reps]; each rep prints
// bench=jsoup n=<n> ops=<rows> ns=<time> result=<checksum>.
import org.jsoup.Jsoup

fun page(n: Int): String {
    val sb = StringBuilder()
    sb.append("<!doctype html><html><head><title>Report</title><meta charset=utf-8>")
    sb.append("<style>td { padding: 2px }</style></head><body>")
    sb.append("<div id=main class='container wide'><h1>Items &amp; prices</h1><table class=items>")
    for (i in 0 until n) {
        sb.append("<tr class='row ").append(if (i % 2 == 0) "even" else "odd").append("' data-id=").append(i).append(">")
        sb.append("<td><a href='/item/").append(i).append("?ref=list'>Item ").append(i).append("</a></td>")
        sb.append("<td class=price>").append(i * 37 % 1000).append(".").append(i % 100).append("</td>")
        sb.append("<td><span class=tag>t").append(i % 7).append("</span> <b>").append("note ".repeat(1 + i % 3)).append("</b>")
        if (i % 10 == 0) sb.append("<p>unclosed paragraph <i>italic")
        sb.append("</td></tr>")
    }
    sb.append("</table></div><footer><p>&copy; kc &lt;bench&gt;</p></footer></body></html>")
    return sb.toString()
}

fun work(html: String): Long {
    val doc = Jsoup.parse(html, "http://example.com/")
    var sum = 0L
    sum += doc.title().length
    val rows = doc.select("table.items tr.row")
    sum += rows.size
    for (a in doc.select("td > a[href]")) sum += a.absUrl("href").length
    for (p in doc.select("td.price")) sum += p.text().toDouble().toLong()
    sum += doc.select("tr.even span.tag").size
    sum += doc.select("[data-id]").filter { it.attr("data-id").toInt() % 3 == 0 }.size
    sum += doc.body().text().length
    // doc.outerHtml() needs java.nio.charset.CharsetEncoder, which kc's
    // runtime library lacks, so the benchmark doesn't serialize.
    for (td in doc.select("td")) sum += td.ownText().length
    return sum
}

fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 2000
    val reps = if (args.size > 1) args[1].toInt() else 1
    val html = page(n)
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(html)
        val t1 = System.nanoTime()
        println("bench=jsoup n=" + n + " ops=" + n + " ns=" + (t1 - t0) + " result=" + res)
    }
}

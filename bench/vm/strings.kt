// StringBuilder and String operations: building, number formatting,
// splitting, searching and joining.
fun main() {
    val start = System.nanoTime()
    val sb = StringBuilder()
    for (i in 0 until 200_000) {
        sb.append(i).append(',')
        if (i % 7 == 0) sb.append("seven").append(';')
    }
    val s = sb.toString()
    val parts = s.split(',')
    var digits = 0
    var sevens = 0
    for (p in parts) {
        if (p.startsWith("seven")) sevens++
        for (c in p) if (c.isDigit()) digits++
    }
    var idx = s.indexOf("seven")
    var found = 0
    while (idx >= 0) {
        found++
        idx = s.indexOf("seven", idx + 1)
    }
    val joined = parts.subList(0, 50_000).joinToString("|") { it.uppercase().reversed() }
    val ns = System.nanoTime() - start
    println("${s.length} ${parts.size} $digits $sevens $found ${joined.length} ${joined.hashCode()}")
    System.err.println("bench-ns $ns")
}

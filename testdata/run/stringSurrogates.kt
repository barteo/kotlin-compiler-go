// Lone surrogates in string literals stay UTF-16 units, not U+FFFD.
const val HIGH = "\uD83D"
const val LOW = "\uDE00"
const val PAIR = HIGH + LOW

fun codes(s: String): String {
    val sb = StringBuilder()
    for (i in 0 until s.length) {
        if (i > 0) sb.append(' ')
        sb.append(s[i].code)
    }
    return sb.toString()
}

fun main() {
    val s = "a\uD800b"
    println(s.length.toString() + ": " + codes(s))
    val p = "\uD83D\uDE00"
    println(p.length.toString() + ": " + codes(p))
    val t = "x${s}\uDBFF"
    println(t.length.toString() + ": " + codes(t))
    println(codes("\uDC00\uD800") + " / " + codes("\uD800\uD800\uDC00"))
    println(PAIR.length.toString() + ": " + codes(PAIR) + " " + (PAIR == p))
    println(codes(HIGH + "-" + LOW))
    val dyn = StringBuilder().append(HIGH).append(LOW).toString()
    println((dyn == PAIR).toString() + " " + dyn.hashCode() + " " + PAIR.hashCode())
    println(("\uD800" == "\uD800").toString() + " " + ("\uD800" == "\uDBFF") + " " + "\uD800".hashCode() + " " + "\uDFFF".hashCode())
    val c = '\uDC01'
    println(c.code.toString() + " " + ("" + c).length + " " + codes("z" + c))
    for (k in arrayOf("\uDC00", "\uD800", "\uFFFD")) {
        when (k) {
            "\uDC00" -> println("low")
            "\uD800" -> println("high")
            else -> println("other " + k.length)
        }
    }
}

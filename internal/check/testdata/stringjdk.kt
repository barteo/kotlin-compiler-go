// The JDK members of java.lang.String that kotlin.String has, as
// TestStringJDKMembers reads them: each line ends with a comment naming
// the warnings it reports, if any, or "error". kotlinc 2.4.21 with JDK 21
// lets String have CharSequence's chars() and codePoints() of JDK 8
// (JvmBuiltInsSignatures' visible signatures), not its other JDK members.
@file:Suppress("UNUSED_VARIABLE")

fun calls(s: String, n: String?) {
    val a = s.chars().count()
    val b = s.codePoints()
    val c: Boolean? = n?.codePoints()?.filter { true }?.map { it }?.allMatch { false }
    val d = s.strip() // error
    val e = s.describeConstable() // error
    val f = s.compareToIgnoreCase("x") // error
    val g = s.trim()
    val h = s.substring(1)
    val i = s.intern()
}

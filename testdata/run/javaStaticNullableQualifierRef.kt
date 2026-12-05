// A reference to a Java class's static member whose left side is written
// with ? or through a type alias, which K2 reads as a qualifier: the
// class's own name (and warns of the ?).
typealias F = java.io.File
typealias NF = java.io.File?
typealias S = java.lang.System

fun main() {
    val sep: () -> String = F?::separator
    val pathSep: () -> String = NF?::pathSeparator
    val plain: () -> String = NF::separator
    val line: () -> String = S?::lineSeparator
    println(sep() == java.io.File.separator)
    println(pathSep() == java.io.File.pathSeparator)
    println(plain() == java.io.File.separator)
    println(line() == System.lineSeparator())
}

// Private delegated top-level properties of one name in two files of a
// package: each file's class has its own field, iso$delegate, as in
// kotlinx-datetime's YearMonthJvm.kt and UtcOffsetJvm.kt.
package app

fun main() {
    println(yearMonth())
    println(utcOffset())
    println(YearMonth())
}

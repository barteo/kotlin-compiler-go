import lib.describe
import lib.nullable

fun main() {
    println(describe<String>())
    println(describe<List<Int>>())
    println(nullable<Int>())
}

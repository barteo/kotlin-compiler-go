fun <T : Byte> byte(t: T): T = t
fun <T : Long> long(t: T): T = t

class Box<T : Short>(val s: T)

fun main() {
    println(byte(1))
    println(byte(300)) // ERROR argument type mismatch: actual type is Int, but Byte was expected
    println(long(1))
    println(Box(70000)) // ERROR argument type mismatch: actual type is Int, but Short was expected
    val i = 1
    println(long(i)) // ERROR argument type mismatch: actual type is Int, but Long was expected
}

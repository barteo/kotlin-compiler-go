// Calls whose only candidates are extensions of other receivers, as K2
// reports them.

fun Int.extFun() = 1
val Int.extProp: Int get() = 2
fun A.twice() = 3
fun B.twice() = 4

class A
class B

fun String.test(s: String?) {
    "".extFun() // ERROR needs a receiver of type Int
    extFun() // ERROR needs a receiver of type Int
    "".extProp // ERROR needs a receiver of type Int
    s.extFun() // ERROR needs a receiver of type Int
    "".twice() // ERROR none of the 2 candidates for 'twice'
}

fun noReceiver() {
    extFun() // ERROR unresolved reference: extFun
}

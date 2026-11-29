// A final static field of the program's Java sources is stable, as in
// K2: an is check or a cast smart casts it. A non-final one isn't: K2
// reports the smart cast it can't make.
fun isCast() {
    if (J.staticFinalJava is String) {
        J.staticFinalJava.length
    }
    if (J.staticNonFinalJava is String) {
        J.staticNonFinalJava.length // ERROR smart cast to 'String' is impossible
    }
}

fun asCast() {
    J.staticFinalJava as String
    J.staticFinalJava.length
}

// Nullability type annotations inside the types of Java declarations, on
// type arguments, wildcards' bounds and array types, as K2 reads them.

fun args(t: TU<Int>, s: String?) {
    t.notNullArg = JavaBox<String?>(null) // ERROR type mismatch
    val a: JavaBox<String> = t.notNullArg
    val b: JavaBox<String> = t.nullableArg // ERROR type mismatch
    val c: JavaBox<String?> = t.nullableArg
    val d: JavaBox<JavaBox<String>> = t.nested // ERROR type mismatch
    val e: String = TU.nullableWild().a // ERROR type mismatch
    TU.take(JavaBox<String?>(null)) // ERROR type mismatch
    TU.take(JavaBox(""))
}

fun arrays(t: TU<Int>) {
    val a: Array<String> = TU.nullableArray() // ERROR type mismatch
    val b: Array<String>? = TU.nullableArray()
    val c: Array<Int> = t.notNullElements()
    val d: Array<String> = JS.nullableElements() // ERROR type mismatch
    val e: Array<out String?> = JS.nullableElements()
}

fun varargs(s: String?) {
    JS.nullableVarargs(null, s)
    JS.nullableVarargArray(null, s) // the array may be null, its elements are platform types
    JS.notNullVarargs(null) // ERROR type mismatch
}

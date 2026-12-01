// Nullability type annotations inside the types of Java declarations and
// jSpecify's null-marked code, read from class files.

fun args(t: TU<Int>, i: TU<Int>.Inner<String>) {
    t.notNullArg = JavaBox<String?>(null) // ERROR type mismatch
    val a: JavaBox<String> = t.notNullArg
    val b: JavaBox<String> = t.nullableArg // ERROR type mismatch
    val c: JavaBox<String?> = t.nullableArg
    val d: JavaBox<JavaBox<String>> = t.nested // ERROR type mismatch
    val e: String = TU.nullableWild().a // ERROR type mismatch
    TU.take(JavaBox<String?>(null)) // ERROR type mismatch
    val f: JavaBox<String> = i.inner // ERROR type mismatch
    val g: JavaBox<String?> = i.inner
}

fun arrays() {
    val a: Array<String> = TU.nullableArray() // ERROR type mismatch
    val b: Array<String> = TU.nullableElements() // ERROR type mismatch
    val c: Array<out String?> = TU.nullableElements()
    TU.notNullVarargs(null) // ERROR type mismatch
}

fun marked(m: NM<String>, b: NB<String?>, bad: NM<String?>) { // ERROR type argument is not within its bounds
    m.s = null // ERROR inferred type is Nothing? but
    m.put(null) // ERROR inferred type is Nothing? but
    m.putUnmarked(null)
    val d: String = m.get()
    val e: String = b.get() // ERROR type mismatch
    NM.raw().put(null) // ERROR inferred type is Nothing? but
    NM.raw().putUnmarked(null)
}

fun supers(s: SelfN) {
    val a: Self<SelfN> = s // ERROR type mismatch
    val b: Self<*> = s
}

// Small warnings, each checked against kotlinc 2.5.0.

@Target(AnnotationTarget.EXPRESSION)
@Retention(AnnotationRetention.SOURCE)
annotation class Ann

@SinceKotlin("99.0") // NEWER_VERSION_IN_SINCE_KOTLIN
fun future() {}

@SinceKotlin("2.4")
fun current() {}

fun <T> T.apply2(f: T.() -> Unit) { f() }

fun receivers() {
    "a".apply2 outer@{
        1.apply2 outer@{
            println(this@outer) // LABEL_NAME_CLASH
        }
    }
    "a".apply2 a@{
        1.apply2 b@{
            println(this@a.length)
        }
    }
}

fun annotated(x: Int): Int {
    var y = x
    @Ann x * x // ANNOTATIONS_ON_BLOCK_LEVEL_EXPRESSION_ON_THE_SAME_LINE RETURN_VALUE_NOT_USED
    @Ann() (x * x) // RETURN_VALUE_NOT_USED
    @Ann
    x * x // RETURN_VALUE_NOT_USED
    y += x
    @Ann x shl 1 // ANNOTATIONS_ON_BLOCK_LEVEL_EXPRESSION_ON_THE_SAME_LINE RETURN_VALUE_NOT_USED
    return y
}

enum class E { A, B }

fun narrowedNull(e: E, something: Any?): Int {
    if (something != null) return 0
    return when (e) {
        E.A -> 1
        E.B -> 2
        something -> 3 // SENSELESS_NULL_IN_WHEN
    }
}

// A property that isn't stable is null or not as the when's own
// branches before make it, not as a smart cast before the when does.
class Unstable(var e: E?) {
    fun outside(): Int {
        if (e == null) return 0
        return when (e) {
            E.A -> 1
            E.B -> 2
            null -> 3
        }
    }

    fun inside(): Int = when (e) {
        null -> 0
        E.A -> 1
        else -> if (e == null) 2 else 3
    }

    fun branches(): Int = when (e) {
        is E -> 0
        null -> 1
    }
}

fun nullTwice(arg: Any?): Int {
    when (arg) {
        null -> return -1
        is String -> return 0
        null -> return 3 // SENSELESS_NULL_IN_WHEN DUPLICATE_BRANCH_CONDITION_IN_WHEN
        else -> return 5
    }
}

fun nullOnce(arg: String?): Int = when (arg) {
    "a" -> 1
    null -> 2
    else -> 3
}

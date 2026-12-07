// REDUNDANT_ELSE_IN_WHEN of a when over a Java enum without entries, of
// a platform type, and over a Java sealed class.
fun empty() = when (A.empty()) {
    null -> "null"
    else -> "else" // WARNING REDUNDANT_ELSE_IN_WHEN
}

fun sealed(base: Base) = when (base) {
    is Sub1 -> 1
    is Sub2 -> 2
    else -> 3 // WARNING REDUNDANT_ELSE_IN_WHEN
}

fun platform() = when (Base.provide()) {
    is Sub1 -> 1
    is Sub2 -> 2
    else -> 3
}

// A when over a Java value of an enum or Boolean type that covers each
// constant may still get null, which kotlinc warns of as
// WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA, on the when keyword, unless a branch
// handles null.

fun enumExpr() = when (Source.color()) { // WARNING WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA
    Color.RED -> 1
    Color.GREEN -> 2
}

fun enumStatement() {
    when (Source.color()) { // WARNING WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA
        Color.RED -> println(1)
        Color.GREEN -> println(2)
    }
}

fun booleanExpr() = when (Source.flag()) { // WARNING WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA
    true -> 1
    false -> 2
}

fun nullBranch() = when (Source.color()) {
    Color.RED -> 1
    Color.GREEN -> 2
    null -> 3
}

fun nullableIs() = when (val c = Source.color()) {
    Color.RED -> 1
    is Color? -> c.hashCode()
}

fun elseBranch() = when (Source.color()) {
    Color.RED -> 1
    else -> 2
}

fun declaredType() = when (val c: Color = Source.color()) {
    Color.RED -> 1
    Color.GREEN -> c.ordinal
}

fun notNull() = when (Source.nonNull()) {
    Color.RED -> 1
    Color.GREEN -> 2
}

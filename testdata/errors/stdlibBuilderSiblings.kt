// Two builders passed to one call have their own variables: Q of select
// has no proper bound until both lambdas are checked, as in K2, where the
// first builder's variable stays one of the call's system. A proper bound
// of Q's own, as l's type, is fixed first, and gives the builder's.

fun <Q> select(a: Q, b: Q): Q = a

fun <R> myBuildList(builder: MutableList<R>.() -> Unit): List<R> {
    val list = mutableListOf<R>()
    list.builder()
    return list
}

fun siblings(l: List<String>) {
    select(buildList { add("") }, buildList { add(1) })
    select(myBuildList { add("") }, myBuildList { add(1) })
    select(run { myBuildList { add("") } }, myBuildList { add(1) })
    val x: List<Any> = select(myBuildList { add("") }, myBuildList { add(1) })
    select(l, myBuildList { add(1) }) // ERROR type mismatch: inferred type is Int but String was expected
    select(run { l }, myBuildList { add(1) }) // ERROR type mismatch: inferred type is Int but String was expected
}

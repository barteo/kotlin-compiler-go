// The values that a not-null Java collection gives lambdas, as their
// parameters and receivers, and that lambdas give as their results, are
// not null either.
fun lambdas(b: B, s: Sub, m: Marked, r: List<String>) {
    println(b.list().let { it ?: r }) // WARNING USELESS_ELVIS
    println(run { b.list() } ?: r) // WARNING USELESS_ELVIS
    println(b.list().let { it?.size }) // WARNING UNNECESSARY_SAFE_CALL
    println(b.list().let { it != null }) // WARNING SENSELESS_COMPARISON
    println(b.map.let { it ?: emptyMap() }) // WARNING USELESS_ELVIS
    println(run { b.field } ?: r) // WARNING USELESS_ELVIS
    println(b.list().also { it?.size }) // WARNING UNNECESSARY_SAFE_CALL
    println(with(b.list()) { this?.size }) // WARNING UNNECESSARY_SAFE_CALL
    println(b.list().run { this?.size }) // WARNING UNNECESSARY_SAFE_CALL
    println(b.list().let { l -> l ?: r }) // WARNING USELESS_ELVIS
    println(b.list().takeIf { it != null } ?: r) // WARNING SENSELESS_COMPARISON
    println(listOf(b.list()).map { it ?: r }) // WARNING USELESS_ELVIS
    println(b.list().let { it!!.size }) // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    println(b.list().let { it } ?: r) // WARNING USELESS_ELVIS
    println(b.list().let { l -> l.let { it ?: r } }) // WARNING USELESS_ELVIS
    println(s.list().let { it ?: r }) // WARNING USELESS_ELVIS
    println(run { s.list() } ?: r) // WARNING USELESS_ELVIS
    println(m.list().let { it ?: r }) // WARNING USELESS_ELVIS
    println(run { m.list() } ?: r) // WARNING USELESS_ELVIS
    println(m.field.let { it?.size }) // WARNING UNNECESSARY_SAFE_CALL
    println(b.plain().let { it ?: r })
    println(run { b.plain() } ?: r)
    println(b.nullable().let { it ?: r })
}

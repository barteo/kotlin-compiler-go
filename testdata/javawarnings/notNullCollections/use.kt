// A Java collection that an annotation makes not null is K2's
// (Mutable)List<T>, both the mutable collection and the read-only one,
// whose null checks are unnecessary or senseless.
fun use(b: B) {
    b.list()!! // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    b.list()?.size // WARNING UNNECESSARY_SAFE_CALL
    b.map!! // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    b.field!! // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    val l = b.list()
    l!! // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    b.nullable()!!
    b.plain()!!
    b.plain()?.size
    val m: MutableList<String> = b.list()
    val r: List<String> = b.list()
    println(b.list() == null) // WARNING SENSELESS_COMPARISON
    println(b.list() ?: m) // WARNING USELESS_ELVIS
    println(b.field != null) // WARNING SENSELESS_COMPARISON
    println(l ?: r) // WARNING USELESS_ELVIS
    when (b.list()) {
        null -> {} // WARNING SENSELESS_NULL_IN_WHEN
        else -> {}
    }
    println(b.nullable() == null)
    println(b.plain() ?: r)
}

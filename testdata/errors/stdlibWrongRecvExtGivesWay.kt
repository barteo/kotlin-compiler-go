// An implicit receiver whose only candidates are generic extensions it
// can't take, the standard library's use of a Closeable for a List,
// gives way to a top-level function, as K2 drops those candidates.
fun use(p: Any?) {}
fun <T> T.extension() {}

fun t(l: List<Int>) {
    with(l) {
        use(1::extension)
        use { it } // ERROR unresolved reference: it
    }
}

fun closeable(r: java.io.StringReader) {
    with(r) {
        use { it.read() } // the Closeable's use still
    }
}

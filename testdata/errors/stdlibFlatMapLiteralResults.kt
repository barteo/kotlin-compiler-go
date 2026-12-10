// kotlinc: -Xcollection-literals -XXLanguage:+EagerLambdaAnalysis
// A lambda whose results are all collection literals doesn't choose
// between Iterable's and Sequence's flatMap: K2 leaves the literals
// postponed. Its body is still checked, with it an Int.
fun literals(b: Boolean) {
    listOf(1).flatMap { [it] } // ERROR ambiguous call: 2 candidates for 'flatMap'
    listOf(1).flatMap { if (b) [it] else [] } // ERROR ambiguous call
    listOf(1, null).flatMap { // ERROR ambiguous call
        if (it == null) return@flatMap []
        [it + 1]
    }
}

fun chosen(b: Boolean) {
    listOf(1).flatMap { if (b) [it] else listOf() }
    listOf(1).flatMap { if (b) return@flatMap []; listOf(it) }
    listOf(1).flatMap { if (b) [it] else sequenceOf() }
}

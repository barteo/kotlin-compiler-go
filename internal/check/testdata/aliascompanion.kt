// The warnings kotlinc 2.5.0 reports of the valid code below, as
// TestResolutionCases reads them. From crv/ignorabilityOnClassMembers: a
// typealias of a built-in type, used as a value, is its companion.
typealias S = String
class A {
    typealias MyTypealias = String
    fun inside() = MyTypealias
}
fun top() = S
fun nested() = A.MyTypealias
fun static() = A.MyTypealias.CASE_INSENSITIVE_ORDER
fun staticTop() = S.CASE_INSENSITIVE_ORDER

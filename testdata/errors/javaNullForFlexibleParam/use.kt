// A null passed for a Java T! decides T, as in K2, unless an explicit type
// argument does, and the argument is then checked against it: a nullable
// one takes the null, and so does a non-null one for a T whose bound is
// annotated neither way. A variable's declared bound doesn't decide it,
// and the null breaks the bound instead.
fun <T> kg(b: JavaBox<T>): String = "kg " + b.a
fun <T : Any> kj(b: JavaBox<T>): String = "kj"

fun valid() {
    kg<String?>(JavaBox(null))
    M.nb<String?>(JavaBox(null))
    M.nb(JavaBox(null))
    M.nb(JavaBox(""))
}

fun invalid() {
    M.nb<String>(JavaBox(null)) // ERROR inferred type is JavaBox<Nothing?> but JavaBox<String!>! was expected
    kj(JavaBox(null)) // ERROR cannot infer type for type parameter 'T'
    M.nn(JavaBox(null)) // ERROR argument type mismatch: type parameter 'T' would be Nothing?, not a subtype of Any
}

// The outer class of an inner class a Java class names by its simple name
// is implied through its supertypes' supertypes: Inner in A<T>.Sub, which
// extends Mid<T>, where Mid<X> extends Outer<X>, is Outer<T>.Inner.
fun consumeInt(i: Int) {}
fun consumeString(s: String) {}

fun test(s: A<Int>.Sub<String>) {
    consumeInt(s.foo().get())
    consumeString(s.foo().get()) // ERROR inferred type is Int! but String was expected
}

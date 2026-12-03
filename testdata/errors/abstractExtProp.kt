// An abstract extension property must be implemented, by one of the same
// receiver type: E doesn't implement (B & Any).
interface Base<B> {
    val B.prop1: String
    val (B & Any).prop2: String
}

class X<E> : Base<E> { // ERROR class 'X' is not abstract and does not implement abstract member 'prop2'
    override val E.prop1: String get() = ""
    override val E.prop2: String get() = "" // ERROR 'prop2' overrides nothing
}

class Y<E> : Base<E> {
    override val E.prop1: String get() = ""
    override val (E & Any).prop2: String get() = ""
}

abstract class AB {
    abstract val Int.p: String
}

class W : AB() // ERROR class 'W' is not abstract and does not implement abstract member 'p'

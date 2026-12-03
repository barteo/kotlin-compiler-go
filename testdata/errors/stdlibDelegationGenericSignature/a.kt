// A Java class implements a generic interface method with a method
// without type parameters, which Kotlin delegation can't call for every
// type argument.
interface KI {
    fun <T> foo(): List<T>
}

class C1(client: JC) : JI by client // ERROR from an interface is generic, but the function

class C2 : KI by JKC() // ERROR from an interface is generic, but the function

class C3(client: JC) : JI by client {
    override fun <C> foo(): List<C> = emptyList()
}

class C4(client: JI) : JI by client

object O : KI {
    override fun <T> foo(): List<T> = emptyList()
}

class C5 : KI by O

// kotlinc: -Xcompanion-blocks-and-extensions
// Companion extensions, as kotlinc's -Xcompanion-blocks-and-extensions:
// statics of the file that the receiver class's name calls, and not its
// instances, its subclasses' names, an object's or a nullable class's.
open class C {
    companion {
        fun block() = 1
    }
    companion object {
        fun obj() = 2
    }
    fun member() = 3
}

class D : C()

object O

class Box<T>

companion fun C.ext(): Int = block() + ext2
companion val C.ext2: Int get() = 4
companion fun C.bad() = member() // ERROR unresolved reference
companion fun C.bad2() = obj() // ERROR unresolved reference
companion fun O.onObject() {} // ERROR receivers of companion extensions cannot be objects
companion fun C?.nullable() {} // ERROR receivers of companion extensions cannot be nullable
companion fun <T> T.typeParam() {} // ERROR receivers of companion extensions cannot be type parameters
companion fun Box<String>.typeArgs() {} // ERROR receivers of companion extensions cannot have type arguments

class Host {
    companion fun C.hosted() {} // ERROR modifier 'companion' is not applicable to 'member function'
}

fun use(c: C) {
    C.ext()
    C.ext2
    c.ext() // ERROR unresolved reference: ext
    D.ext() // ERROR a companion extension of C
    ext() // ERROR unresolved reference: ext
}

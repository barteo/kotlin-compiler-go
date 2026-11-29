open class Base {
    open inline fun opened() {} // ERROR 'inline' modifier is not allowed on virtual members
    inline fun closed() {}
    private inline fun hidden() {}
    open inline val prop: Int get() = 1 // ERROR 'inline' modifier is not allowed on virtual members
    open val getter: Int inline get() = 1 // ERROR 'inline' modifier is not allowed on virtual members
}

interface Iface {
    inline fun member() {} // ERROR 'inline' modifier is not allowed on virtual members
    private inline fun helper() {}
}

open class Derived : Base() {
    override fun toString() = ""
    final override inline fun opened() {}
}

class Final : Base() {
    override inline fun opened() {}
}

class Fields {
    inline val withField: Int = 1 // ERROR inline property cannot have a backing field
    inline val computed: Int get() = 1
}

fun main() {}

// An inline property's accessors, or an accessor declared inline, can't
// declare local functions or classes either.
inline val inlineProp: Int
    get() {
        fun local() {} // ERROR local functions are not yet supported in inline functions
        class Local // ERROR local classes are not yet supported in inline functions
        return 1
    }

val inlineGetter: Int
    inline get() {
        fun local() {} // ERROR local functions are not yet supported in inline functions
        return 1
    }

// kotlinc: -Xcompanion-blocks-and-extensions
// Companion blocks, as kotlinc's -Xcompanion-blocks: their members are the
// statics of their class, which its own name qualifies and its body sees
// unqualified, but not its instances, its subclasses' names or the body of
// a static member's this.
open class C<T>(val name: String) {
    companion {
        val count = 1
        fun create() = C<String>("c$count")
        fun bad() = name // ERROR unresolved reference
        fun tp(t: T) {} // ERROR unresolved or unsupported type: T
        val C<T>.ext: Int get() = 1 // ERROR extension members are not allowed in companion blocks
        class Nested // ERROR class is not allowed in companion blocks
        init {} // ERROR initializer is not allowed in companion blocks
        companion {} // ERROR companion blocks cannot be nested
    }
    companion object {
        fun create() = 2
        fun other() = 3
    }
    fun inside() = create().name + count
}

class D : C<Int>("d") {
    fun sub() = create().name + count
}

object O {
    companion {} // ERROR companion blocks are not allowed in object
}

interface I {
    companion {
        lateinit var s: String // ERROR lateinit properties are not allowed in companion blocks of interfaces
    }
}

fun use(c: C<Int>) {
    val a: C<String> = C.create()
    val b: Int = C.Companion.create()
    C.other()
    D.create() // ERROR unresolved reference: create
    c.count // ERROR unresolved reference: count
    C.missing() // ERROR unresolved reference: missing
}

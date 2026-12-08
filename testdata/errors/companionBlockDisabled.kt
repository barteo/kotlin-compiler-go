// Companion blocks and companion extensions are experimental in Kotlin
// 2.5: as kotlinc without -Xcompanion-blocks, a block is reported, and
// its members are declared, but their uses are reported too. Without
// -Xcompanion-blocks-and-extensions, companion extensions declare nothing.
class C(val name: String) {
    companion { // ERROR The feature "companion blocks" is experimental
        fun create() = C("")
        val C.ext: Int get() = 1 // ERROR extension members are not allowed in companion blocks
    }
}

companion fun C.foo() = 1 // ERROR The feature "companion extensions" is experimental
companion val C.bar = 1 // ERROR not applicable inside 'file'

fun use(c: C) {
    C.create() // ERROR The feature "companion blocks" is experimental
    c.foo() // ERROR unresolved reference
    c.bar // ERROR unresolved reference
}

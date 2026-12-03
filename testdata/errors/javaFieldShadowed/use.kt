package use

import base.A
import base.C

open class Mid : A() {
    private val f = ""
}

class Sub : Mid() {
    fun bar() = f // ERROR clashed with Kotlin property 'val f: String'
    fun assign() {
        f = "x" // ERROR clashed with Kotlin property 'val f: String'
    }
    fun viaSuper(): String {
        super<Mid>.f = "y" // ERROR clashed with Kotlin property 'val f: String'
        return super<Mid>.f // ERROR clashed with Kotlin property 'val f: String'
    }
}

class Direct : A() {
    fun bar() = f
    fun assign() {
        f = "x"
    }
}

// A property of the companion object with a backing field clashes with
// the Java field too, wherever this's field is read, assigned or
// referenced.
class WithCompanion : A() {
    companion object {
        var f = "companion"
    }

    fun read() = f // ERROR clashed with Kotlin property 'var f: String'
    fun assign() {
        f = "x" // ERROR clashed with Kotlin property 'var f: String'
    }
    fun ref() = this::f // ERROR clashed with Kotlin property 'var f: String'
    fun companionRead() = Companion.f
}

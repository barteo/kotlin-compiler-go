// kotlinc: -Xcollection-literals
// A return type that doesn't resolve is only the type written alike, and
// an override without a visibility modifier has the overridden one's.
class ErrorInMain {
    companion object {
        operator fun of(vararg vs: Int): Unresolved = null // ERROR unresolved
        operator fun of(): ErrorInMain = ErrorInMain() // ERROR return types of operator 'of' overloads must be
    }
}

class ErrorInOther {
    companion object {
        operator fun of(vararg vs: Int): ErrorInOther = ErrorInOther()
        operator fun of(): Unresolved = null // ERROR return types of operator 'of' overloads must be 'ErrorInOther'
    }
}

abstract class OfProvider<T> {
    abstract protected fun of(): T
}

class InheritedMismatch {
    companion object : OfProvider<InheritedMismatch>() {
        override operator fun of(): InheritedMismatch = InheritedMismatch() // ERROR operator 'of' overloads must have the same visibility
        operator fun of(vararg ss: String): InheritedMismatch = InheritedMismatch()
    }
}

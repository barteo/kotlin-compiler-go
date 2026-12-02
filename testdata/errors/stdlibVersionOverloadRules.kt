// Version overloading is stable in Kotlin 2.5 (KT-80852, KT-86090):
// @IntroducedAt needs no opt-in, and a function with such parameters must
// be in a final class, whatever its own modality, which kotlinc 2.4 also
// required of the function (INVALID_VERSIONING_ON_NONFINAL_FUNCTION). A
// final override's parameters may take their default values from the
// function it overrides, and default values may have object expressions
// (2.4's VERSION_OVERLOADS_TOO_COMPLEX_EXPRESSION).
open class Open {
    open fun open(a: Int = 0, @IntroducedAt("1") b: Int = 1) {} // ERROR must be in final classes
    fun final(a: Int = 0, @IntroducedAt("1") b: Int = 1) {} // ERROR must be in final classes
    private fun private(a: Int = 0, @IntroducedAt("1") b: Int = 1) {} // ERROR must be in final classes
    constructor(a: Int = 0, @IntroducedAt("1") b: Int = 1)
}

abstract class Abstract {
    abstract fun abstract(a: Int = 0, @IntroducedAt("1") b: Int = 1) // ERROR must be in final classes
}

sealed class Sealed {
    fun final(a: Int = 0, @IntroducedAt("1") b: Int = 1) {} // ERROR must be in final classes
}

interface Interface {
    fun member(a: Int = 0, @IntroducedAt("1") b: Int = 1) {} // ERROR must be in final classes
    private fun private(a: Int = 0, @IntroducedAt("1") b: Int = 1) {} // ERROR must be in final classes
}

open class Base {
    open fun render(prefix: String = "O", suffix: String = "K") = prefix + suffix
    open fun plain(prefix: String, suffix: String) = prefix + suffix
}

class Override : Base() {
    override fun render(prefix: String, @IntroducedAt("1") suffix: String) = prefix + suffix
    override fun plain(prefix: String, @IntroducedAt("1") suffix: String) = prefix + suffix // ERROR can only be used on optional parameters
}

open class OpenOverride : Base() {
    final override fun render(prefix: String, @IntroducedAt("1") suffix: String) = prefix + suffix // ERROR must be in final classes
}

class Final {
    fun objects(a: Any = object {}, @IntroducedAt("1") b: Any = object {}) = b
    fun local() {
        fun f(a: Int = 0, @IntroducedAt("1") b: Int = 1) {} // ERROR local functions cannot
    }
}

// kotlinc: -Xcompanion-blocks -Xcollection-literals
class Good {
    companion object {
        operator fun of(vararg s: String): Good = Good()
    }
}

class Member {
    operator fun of(vararg s: String): Member = Member() // ERROR must be a member of companion
}

class Ext {
    companion object {
        operator fun Ext.of(vararg s: String): Ext = Ext() // ERROR must not have an extension receiver
    }
}

class Defaults {
    companion object {
        operator fun of(vararg s: String = arrayOf()): Defaults = Defaults() // ERROR must not have parameters with default values
    }
}

class NullableRet {
    companion object {
        operator fun of(vararg s: String): NullableRet? = null // ERROR must not be nullable
    }
}

class Unrelated {
    companion object {
        operator fun of(vararg s: String): Good = Good() // ERROR must be 'Unrelated'
    }
}

class NoVararg {
    companion object {
        operator fun of(s: String): NoVararg = NoVararg() // ERROR exactly one vararg overload
    }
}

class TwoVarargs {
    companion object {
        operator fun of(vararg s: String): TwoVarargs = TwoVarargs() // ERROR exactly one vararg overload
        operator fun of(x: Int, vararg s: String): TwoVarargs = TwoVarargs() // ERROR exactly one vararg overload
    }
}

class Mismatch {
    companion object {
        operator fun of(vararg s: String): Mismatch = Mismatch()
        operator fun of(n: Int): Mismatch = Mismatch() // ERROR parameter types of operator 'of' overloads
    }
}

class Old {
    @Deprecated("", level = DeprecationLevel.ERROR)
    companion object {
        operator fun of(vararg s: String): Old = Old()
    }
}

fun test() {
    val o: Old = ["a"] // ERROR 'Old.Companion' is deprecated
    val g: Good = ["a", 1] // ERROR type mismatch
    val c: CharSequence = ['a'] // ERROR collection literal cannot be resolved
    val n: Int = [1] // ERROR collection literal cannot be resolved
}

class Scope {
    @Deprecated("gone", level = DeprecationLevel.HIDDEN)
    fun menu(open: Boolean, content: () -> String): String = content()
}

fun f1(s: Scope) = s.menu(true) { "a" } // ERROR unresolved reference
fun f2(s: Scope) = with(s) { menu(true) { "b" } } // ERROR unresolved reference

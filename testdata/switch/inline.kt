// The whens of the program's inline functions, whose copies read the
// $WhenMappings of the function's class, as kotlinc's copied bytecode
// does, in this file and others (see TestWhenSwitches).
package sw

inline fun inl(e: E) = when (e) { E.C -> 1; E.A -> 2; else -> 3 }

inline fun inlDefault(e: E, n: Int = when (e) { E.D -> 4; else -> 5 }) = n

class InlH {
    fun own(e: E) = when (e) { E.B -> 0; else -> 1 }
    inline fun g(f: F) = when (f) { F.Y -> "y"; F.X -> "x" }
    fun selfCopy(f: F) = g(f)
}

object InlO {
    inline fun k(e: E, b: (E) -> Int) = when (e) { E.B -> b(e); else -> 0 }
}

interface InlI {
    fun i(f: F) = when (f) { F.X -> 1; F.Y -> 2 }
}

class InlU {
    fun use(e: E) = inl(e)
    fun useDefault(e: E) = inlDefault(e)
    fun use2(h: InlH, f: F) = h.g(f)
    fun mine(e: E) = when (e) { E.A -> 9; else -> 8 }
    // The lambda is this class's code, which maps through its own.
    fun lam(e: E) = InlO.k(e) { when (it) { E.C -> 1; else -> 2 } }
    fun other(e: E) = otherInl(e)
}

fun inlTop(e: E) = inl(e) + when (e) { E.B -> 1; else -> 0 }

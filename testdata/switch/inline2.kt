// Inline functions whose copies in inline.kt read this file's
// $WhenMappings (see TestWhenSwitches).
package sw

fun mine2(f: F) = when (f) { F.Y -> 0; F.X -> 1 }

inline fun otherInl(e: E) = when (e) { E.D -> 1; E.B -> 2; else -> 0 }

fun useHere(e: E) = otherInl(e) + inl(e)

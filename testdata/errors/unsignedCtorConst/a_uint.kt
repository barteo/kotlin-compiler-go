// kotlinc: -Xallow-kotlin-package
// A call of an unsigned type's constructor with a constant argument is a
// constant, for the program's own kotlin.UInt.
package kotlin

@Suppress("INLINE_CLASS_DEPRECATED")
inline class UInt(private val i: Int)

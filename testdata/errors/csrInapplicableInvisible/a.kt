// kotlinc: -Xcontext-sensitive-resolution
// As K2 has it, of a property whose context argument isn't found and
// another file's private one, the private one is the more applicable: its
// INVISIBLE_REFERENCE gives way to the name resolved by the expected type,
// C.inapplicableAndInvisible. A property that is both reports only its
// NO_CONTEXT_ARGUMENT, which keeps the expected type from resolving it.
package ppp

fun takesC(c: C) {}

fun test() {
    takesC(onlyInapplicable) // ERROR no context argument
    takesC(inapplicableAndInvisible)
    takesC(invisibleInapplicable) // ERROR no context argument
    val b: C = inapplicableAndInvisible
}

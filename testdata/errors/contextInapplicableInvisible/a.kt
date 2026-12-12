// Of a property whose context argument isn't found and another file's
// private one, K2 resolves the private one, which is only invisible.
package ppp

fun takesC(c: C) {}

fun test() {
    takesC(onlyInapplicable) // ERROR no context argument
    takesC(inapplicableAndInvisible) // ERROR it is private in file
    takesC(invisibleInapplicable) // ERROR no context argument
}

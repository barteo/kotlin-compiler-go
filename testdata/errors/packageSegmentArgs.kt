// The type arguments written on a type's package segments, which only
// warn on an enclosing package, are resolved all the same, as K2 does:
// a name in them that doesn't resolve is reported.
package p1.p2

class C

fun f() {
    val a: p1<Unresolved>.p2.C? = null // ERROR unresolved or unsupported type: Unresolved
    val b: p1.p2<Unresolved2>.C? = null // ERROR type arguments are not allowed for packages
    val c: p1<Array<Unresolved3>>.p2.C? = null // ERROR unresolved or unsupported type: Unresolved3
    val d: p1<String>.p2.C? = null
}

fun g(x: p1<Unresolved4>.p2.C) {} // ERROR unresolved or unsupported type: Unresolved4

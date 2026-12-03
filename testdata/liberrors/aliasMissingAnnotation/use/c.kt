// deps: lib2
// An annotation by a typealias whose class the class path doesn't have.
import wrapper.KAnn // ERROR unresolved import

@KAnn // ERROR cannot access class 'some.my.Ann'
fun foo() {}

// Another module's internal and private declarations are invisible,
// not unresolved, as in K2.
import p.*

fun test(a: A) {
    a.internalProp // ERROR cannot access 'internalProp': it is internal
    a.privateProp // ERROR cannot access 'privateProp': it is private
    a.internalFun() // ERROR cannot access 'internalFun': it is internal
    a.privateFun() // ERROR cannot access 'privateFun': it is private
    topInternal // ERROR cannot access 'topInternal': it is internal
    topPrivate() // ERROR cannot access 'topPrivate': it is private
    a.missing // ERROR unresolved reference: missing
}

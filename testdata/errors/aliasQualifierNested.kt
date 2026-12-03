// As in K2, a typealias as a qualifier gives only its class's companion:
// the nested classes aren't reached through it, generic or not.
class Plain {
    class Nested

    object O

    companion object {
        fun f() = 1
    }
}

class Generic<T> {
    class Nested
}

typealias TP = Plain
typealias TA = Generic<Double>

fun t() {
    TP.f()
    TP.Nested() // ERROR unresolved reference: Nested
    TP.O // ERROR unresolved reference: O
    TA.Nested() // ERROR unresolved reference: Nested
    Plain.Nested()
}

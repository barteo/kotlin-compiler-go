// In an enum entry's arguments, the companion object is the implicit
// receiver: run { } is Companion.run { }, which uses the companion before
// it is initialized.
enum class E(val p: Any? = null) {
    X,
    S(run { 1 }), // ERROR companion object of enum class 'E' is uninitialized here
    ;
    companion object
}

class A(val x: Int) {
    constructor() : this(run { 1 })
    companion object
}

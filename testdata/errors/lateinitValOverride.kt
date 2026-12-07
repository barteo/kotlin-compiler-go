// A lateinit val, which K2 rejects, can't be overridden by a val either
// (LATEINIT_VAL_OVERRIDDEN_BY_VAL), of the nearest class that declares it,
// though a var or another lateinit val can override it.
open class Base {
    open lateinit val bar: String // ERROR 'lateinit' modifier is allowed only on mutable properties
}

class Derived : Base() {
    override val bar: String = "" // ERROR 'lateinit val' property 'bar' defined in 'Base' cannot be overridden by 'val' property
}

class Getter : Base() {
    override val bar: String get() = "" // ERROR 'lateinit val' property 'bar' defined in 'Base'
}

class Var : Base() {
    override var bar: String = ""
}

open class Again : Base() {
    override lateinit val bar: String // ERROR 'lateinit' modifier is allowed only on mutable properties
}

class Nearest : Again() {
    override val bar: String = "" // ERROR 'lateinit val' property 'bar' defined in 'Again'
}

// A class delegated to isn't a supertype, but kotlinc finds a cycle
// through it, and reports it rather than that the class is final; a
// typealias of the class itself is recursive.
class B(val b: B) : B by b // ERROR there's a cycle in the inheritance hierarchy for this type

typealias H = G // ERROR recursive type alias in expansion: H

class G(val h: G) : H by h // ERROR there's a cycle in the inheritance hierarchy for this type

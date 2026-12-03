// deps: lib2
import c.C

// As with a data class, the property of a value class's parameter is read
// by the generated equals, hashCode and toString: its class's supertypes
// must be on the class path.
@JvmInline
value class Some(val x: C) // ERROR cannot access 'a.A' which is a supertype of 'c.C'

class Plain(val x: C)

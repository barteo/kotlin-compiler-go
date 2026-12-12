// Java declarations kotlinc sees as flexible or raw, and cycles through
// Java sources, where kc reported errors kotlinc doesn't.

// A raw type's synthetic property keeps its declared type arguments:
// only T is erased.
fun raw() {
    val g = Generic.create()
    g.getFoo()[0].length // ERROR unresolved reference
    g.foo[0].length
    g.child.children[0].foo[0].length
}

// out T of a Java class, for T := String?, is out String!.
fun outPlatform(b: Box<String?>) {
    val a: Any = b.narrow(Box(null)).a
    val c: Any = b.a // ERROR type mismatch
}

// A SAM constructor's nullable type argument makes the lambda's declared
// parameter types flexible.
fun sam(): Fun<String?> = Fun<String?> { x: String -> x }
fun samBoth(): Fun<String?> = Fun<String?> { x: String? -> null }

// A cycle through Java sources is reported on the supertypes that lead
// back, and a nested class's superclass, an inner class of the Java
// class, needs no receiver (see cyclesAcrossFiles for other files).
open class CycleI : CycleK() // ERROR cycle in the inheritance hierarchy
open class CycleK : Cyc() // ERROR cycle in the inheritance hierarchy

open class NestK : Nest() { // ERROR cycle in the inheritance hierarchy
    class Q : Nested()
}

// A star projection inside the type of an @OnlyInputTypes variable's
// input is an ordinary type argument, not a captured type: contains of a
// List<List<*>> can't infer T from a Set<Int>, whose common supertype
// with List<*> is neither, as in K2. A star the receiver's type argument
// is itself stays a capture, which kc leaves unchecked.

class Inv<T>(val t: T)

fun rejected(l: List<List<*>>, m: Map<List<*>, Int>) {
    l.contains(setOf(1)) // ERROR must be mentioned in input types
    m.get(setOf(1)) // ERROR must be mentioned in input types
    l.indexOf(setOf(1)) // ERROR must be mentioned in input types
}

fun accepted(l: List<List<*>>, x: List<*>, i: List<Inv<*>>, y: Inv<*>, n: List<Inv<out Number>>, s: Collection<Map<String, *>>, z: Map<String, Any?>) {
    (l as List<*>).contains(1)
    l.contains(listOf(1))
    l.contains(x)
    i.contains(y)
    i.contains(Inv(1))
    n.contains(Inv(1))
    z in s
    mapOf<Any?, Int>().get("a")
}

// A builder's variable fixed on demand takes the type its proper lower
// bounds give it, as in K2, where another variable in a bound is any
// type: V of getOrPut's result is MutableSet<String>, which mutableSetOf's
// T is then inferred from.

fun valid(set: MutableSet<String>) {
    buildMap {
        put(0, set)
        getOrPut(42) { mutableSetOf() }.add("42")
    }
    buildMap {
        this[0] = set
        getOrPut(42) { mutableSetOf() }.add("42")
    }
}

fun invalid(set: MutableSet<String>) {
    buildMap {
        put(0, set)
        getOrPut(42) { mutableSetOf() }.add(42) // ERROR type mismatch
    }
}

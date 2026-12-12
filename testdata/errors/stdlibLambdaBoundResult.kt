// kotlinc: -Xcollection-literals
// A lambda passed for a call's type variable, whose expected result only
// the variable's function-typed bound gives, infers each value it returns
// with the others, as K2's lambda result variable: [] and emptySet() take
// Set<Int> from [1] (KT-85842). Its expected type alone gives none.
fun <T> id(t: T): T = t

fun bound() {
    val a: () -> Set<*> = id(lbl@{ if (true) return@lbl emptySet(); setOf(1) })
    val b: () -> Set<*> = id(lbl@{ if (true) return@lbl []; [1] })
    val c: () -> (() -> Set<*>) = id { lbl@{ if (true) return@lbl []; [1] } }
    val d: () -> (() -> Set<*>) = id(id { lbl@{ if (true) return@lbl []; [1, 2, 3] } })
}

fun declared() {
    val a: Set<*> = [] // ERROR cannot infer type for type parameter 'T'
    val b: () -> Set<*> = lbl@{ if (true) return@lbl []; [1] } // ERROR cannot infer type for type parameter 'T'
    val c: () -> (() -> Set<*>) = { lbl@{ if (true) return@lbl []; [1] } } // ERROR cannot infer type for type parameter 'T'
    val d: () -> Set<Int> = id(lbl@{ if (true) return@lbl ""; [1] }) // ERROR type mismatch
}

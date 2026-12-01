// A Java type parameter without constraints isn't inferred as its bound,
// as in K2: only one tied to another variable is.

fun rejected() {
    J.make() // ERROR cannot infer type for type parameter
    val x = J.make() // ERROR cannot infer type for type parameter
    J.run { 1 } // ERROR cannot infer type for type parameter
    J.take(J.make()) // ERROR cannot infer type for type parameter
    val s: J<*> = J.make() // ERROR cannot infer type for type parameter
    J.v() // ERROR cannot infer type for type parameter
    J.Comp { 1 } // ERROR cannot infer type for type parameter
}

fun accepted() {
    J.run(J.Comp { 1 })
    println(J.v())
    val c: CharSequence = J.v()
}

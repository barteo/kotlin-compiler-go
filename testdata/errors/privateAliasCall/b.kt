// Another file's private typealias constructs nothing next to a
// function of its name, which is called, as in kotlinc; alone, it is
// invisible.
package b

val s: String = a.A3("")
val b = a.A2("") // ERROR cannot access 'A2': it is private in file

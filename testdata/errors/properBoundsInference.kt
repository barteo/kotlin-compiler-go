// A type argument inferred out of a proper bound of its type parameter:
// K2 can't infer it (CANNOT_INFER_PARAMETER_TYPE), and the argument
// whose type puts it out of the bound doesn't fit (ARGUMENT_TYPE_MISMATCH),
// as doesn't the call that is an argument for a parameter of a proper
// type. Out of the bound by a declaration's type, there is no argument
// to blame.
class Inv<T>
class Out<out T>

fun <T : Number> one(t: T): T = t
fun <T : Number> inv(x: Inv<T>): T = TODO()
fun <T : Number> out(x: Out<T>): T = TODO()
fun <T : Number> create(): Inv<T> = TODO()
fun take(x: Inv<String>) {}

fun test() {
    one("") // ERROR cannot infer type for type parameter 'T'
    inv(Inv<String>()) // ERROR argument type mismatch
    out(Out<String>()) // ERROR cannot infer type for type parameter 'T'
    take(create()) // ERROR argument type mismatch
    val x: Inv<String> = create() // ERROR cannot infer type for type parameter 'T'
}

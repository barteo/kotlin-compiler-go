// The classes of the program's inline functions' lambdas and objects, and
// their copies: a copy creates objects of the function's own class, or,
// where a lambda it inlines or a reified type argument changes the
// class's code, regenerates the class, named after the copy's outermost
// call, Caller$method$$inlined$fn$N, lambdas and objects numbered
// together. See also testdata/smap/inlineCopies.
package ic

interface Action { fun run(): String }
fun interface FI { fun go(): Int }

inline fun captureNothing(): () -> Int = { 42 }
inline fun captureLocal(x: Int): () -> Int { val y = x + 1; return { y * 2 } }
inline fun lambdaOf(crossinline f: () -> Int): () -> Int = { f() + 1 }
inline fun <reified T> reifiedLambda(): () -> String = { T::class.java.name }
inline fun <reified T> reifiedUnused(crossinline f: () -> Int): () -> Int = { 3 }
inline fun samOf(crossinline f: () -> Int): FI = FI { f() * 3 }
inline fun action(crossinline f: () -> String): Action = object : Action {
    override fun run() = "[" + f() + "]"
}
inline fun twice(crossinline f: () -> String): Action = action { f() + f() }
inline fun twiceLambda(crossinline f: () -> Int): () -> Int = lambdaOf { f() * 2 }
inline fun mixed(crossinline f: () -> Int): Pair<() -> Int, Action> =
    { f() } to object : Action { override fun run() = "" + f() }
inline fun objWithLambda(crossinline f: () -> Int): Action = object : Action {
    override fun run(): String { val g = { f() + 5 }; return "" + g() }
}
inline fun nest(): () -> () -> Int = { { 1 } }
inline fun objObj(): Any = object { override fun toString() = object { override fun toString() = "o" }.toString() }
inline fun lamObj(): () -> Any = { object { } }
inline fun dflt(f: () -> Int = { 2 }): Int = f()
fun length(s: String) = s.length
inline fun refOf(): (String) -> Int = ::length
private inline fun privLambda(crossinline f: () -> Int): () -> Int = { f() - 1 }
private inline fun privNothing(): () -> Int = { 7 }
fun usePriv() = privLambda { 1 }() + privNothing()()

class Holder(val v: Int) {
    inline fun mem(): () -> Int = { v }
    inline fun memx(crossinline f: () -> Int): () -> Int = { v + f() }
}

class Caller {
    fun go(): List<Any> {
        val g: () -> Int = { 9 }
        return listOf(
            captureNothing(), captureLocal(3), lambdaOf { 1 }, lambdaOf(g),
            reifiedLambda<String>(), reifiedUnused<Int> { 4 }, samOf { 2 },
            twice { "t" }, twiceLambda { 4 }, mixed { 5 }, objWithLambda { 6 },
            nest(), objObj(), lamObj(), dflt(), refOf(), Holder(1).mem(), Holder(2).memx { 3 },
        )
    }
}

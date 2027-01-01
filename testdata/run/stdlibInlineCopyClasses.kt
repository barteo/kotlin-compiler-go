// The classes of the program's inline functions' lambdas and objects in
// their copies, named as kotlinc's: the function's own class where the
// copy doesn't change its code, else a class regenerated at the call
// site, Caller$method$$inlined$fn$N, named after the outermost call and
// never a singleton.

interface Action { fun run(): String }
fun interface FI { fun go(): Int }

inline fun captureNothing(): () -> Int = { 42 }
inline fun lambdaOf(crossinline f: () -> Int): () -> Int = { f() + 1 }
inline fun <reified T> reifiedLambda(): () -> String = { T::class.java.simpleName }
inline fun samOf(crossinline f: () -> Int): FI = FI { f() * 3 }
inline fun action(crossinline f: () -> String): Action = object : Action {
    override fun run() = "[" + f() + "]"
}
inline fun twice(crossinline f: () -> String): Action = action { f() + f() }
inline fun twiceLambda(crossinline f: () -> Int): () -> Int = lambdaOf { f() * 2 }
inline fun objWithLambda(crossinline f: () -> Int): Action = object : Action {
    override fun run(): String { val g = { f() + 5 }; return "" + g() }
}

class K {
    fun go() {
        val g: () -> Int = { 9 }
        val fs = listOf(captureNothing(), lambdaOf { 1 }, lambdaOf(g), twiceLambda { 4 })
        for (f in fs) println(f.javaClass.name + " " + f())
        val r = reifiedLambda<String>()
        println(r.javaClass.name + " " + r())
        val s = samOf { 2 }
        println(s.javaClass.name + " " + s.go())
        for (a in listOf(twice { "t" }, objWithLambda { 6 })) println(a.javaClass.name + " " + a.run())
        println(lambdaOf { 1 } === lambdaOf { 1 })
    }
}

fun main() = K().go()

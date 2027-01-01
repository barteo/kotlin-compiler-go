package c

interface Action { fun run(): String }
fun interface FI { fun go(): Int }

inline fun captureNothing(): () -> Int = { 42 }
inline fun lambdaOf(crossinline f: () -> Int): () -> Int = { f() + 1 }
inline fun <reified T> reifiedLambda(): () -> String = { T::class.java.name }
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
private inline fun privLambda(crossinline f: () -> Int): () -> Int = { f() - 1 }
fun usePriv() = privLambda { 1 }()

// kotlinc: -XXLanguage:+InferThrowableTypeParameterToUpperBound
// A Java method's type parameter bounded by Throwable that only a SAM
// argument's interface type has, not its function type, is inferred to
// its bound, as K2 does with InferThrowableTypeParameterToUpperBound.

fun <T, E : Throwable> kotlinCompute(action: Computable<T, E>): T = action.compute()

fun test() {
    val a: String = Helper.compute { "a" }
    val b: String = Helper.compute<String, _> { "b" }
    val c: String = Helper.computeException { "c" }
    val d: String = Helper.computeNumber { "d" } // ERROR cannot infer
    val e = Helper.create() // ERROR cannot infer
    val f = Helper.wrap { "f" } // ERROR cannot infer
    val g: String = kotlinCompute { "g" } // ERROR cannot infer
}

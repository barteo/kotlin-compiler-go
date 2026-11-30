// An overload chosen by a lambda's result type needs the lambda's
// parameter types: a variable whose lower bounds are only variables of no
// type yet gives none, which is ambiguous, unless a variable bounds it
// from above, which it is semi-fixed to (KT-81254).

interface MyFlow<E>

fun <U> myCombine(flows: MyFlow<out U>, transform: (MutableCollection<U>) -> Unit) {}

fun <F> materializeFlow(): MyFlow<F> = TODO()
fun <F3> materializeFlow3(): MyFlow<F3> = TODO()
fun <F4> materializeFlow4(): MyFlow<F4> = TODO()

@OptIn(kotlin.experimental.ExperimentalTypeInference::class)
@OverloadResolutionByLambdaReturnType
@JvmName("myMap1")
fun <T1> MutableCollection<out T1>.myMap(transform: (T1) -> String) {}

@OptIn(kotlin.experimental.ExperimentalTypeInference::class)
@OverloadResolutionByLambdaReturnType
@JvmName("myMap2")
fun <T2> MutableCollection<out T2>.myMap(transform: (T2) -> Int) {}

class MyPair<R1, R2>

@OptIn(kotlin.experimental.ExperimentalTypeInference::class)
@OverloadResolutionByLambdaReturnType
@JvmName("myMapWithArg1")
fun <T1> MutableCollection<out T1>.myMapWithArg(v1: MyFlow<out T1>, v2: MyFlow<in T1>, transform: (T1) -> MyPair<String, in T1>) {}

@OptIn(kotlin.experimental.ExperimentalTypeInference::class)
@OverloadResolutionByLambdaReturnType
@JvmName("myMapWithArg2")
fun <T2> MutableCollection<out T2>.myMapWithArg(v1: MyFlow<out T2>, v2: MyFlow<in T2>, transform: (T2) -> MyPair<Int, in T2>) {}

fun main() {
    myCombine(materializeFlow()) { w ->
        w.add("")
        w.myMap { "" }
    }
    myCombine(materializeFlow()) { w ->
        w.myMap { "" } // ERROR ambiguous
        w.add("")
    }
    myCombine(materializeFlow()) { w ->
        w.myMapWithArg(materializeFlow3(), materializeFlow4()) { MyPair<String, Int>() }
        w.add(123)
    }
    myCombine(materializeFlow()) { w ->
        w.myMapWithArg(materializeFlow3(), materializeFlow4()) { MyPair<String, Int>() }
        w.add("") // ERROR type mismatch
    }
}

// The diagnostics kotlinc 2.5.0 reports of the code below, as
// TestResolutionCases reads them (error for an error), from
// callResolution/eagerLambdaAnalysis/*FeatureDisabled: without
// EagerLambdaAnalysis, off in 2.5, @OverloadResolutionByLambdaReturnType
// checks the lambda once, against the first candidate's function type,
// and the lambda's input types stay fixed in the candidate chosen.
@file:OptIn(ExperimentalTypeInference::class)

import kotlin.experimental.ExperimentalTypeInference

@OverloadResolutionByLambdaReturnType
fun submit1(x: () -> Unit) {}
@OverloadResolutionByLambdaReturnType
fun submit1(x: () -> String): String = ""

@OverloadResolutionByLambdaReturnType
fun submit2(x: () -> String): String = ""
@OverloadResolutionByLambdaReturnType
fun submit2(x: () -> Unit) {}

fun submits() {
    submit1 { "" }.length // UNUSED_EXPRESSION error
    submit2 { "" }.length // error
}

class Inv<T>(val x: T)

@OverloadResolutionByLambdaReturnType
fun <T> Inv<out T>.debounce(timeoutMillis: (T) -> Int): Inv<T> = TODO()

@JvmName("debounceDuration")
@OverloadResolutionByLambdaReturnType
fun <T> Inv<out T>.debounce(timeout: (T) -> String): Inv<T> = TODO()

fun foo1(x: Inv<Int>) {}
fun foo2(x: Inv<Any>) {}
fun foo3(x: Inv<Any>) {}
fun foo3(x: Any) {}

fun debounces(x: Inv<Int>) {
    val d = x.debounce { 0 }.x.div(1)
    val y0 = x.debounce { 1 }
    val y1: Inv<Int> = x.debounce { 2 }
    val y2: Inv<Any> = x.debounce { 3 } // error
    val y3: Inv<*> = x.debounce { 4 }
    val y4: Any = x.debounce { 5 }
    foo1(x.debounce { 6 })
    foo2(x.debounce { 7 }) // error
    foo3(x.debounce { 8 })
}

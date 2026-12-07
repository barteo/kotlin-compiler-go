// A lambda branch whose parameters' types nothing infers is an error type
// to K2, which the common supertype of the branches leaves out: with a
// branch that throws, the function's inferred type is Nothing
// (callableReferenceHangsInFixationFinder.kt). With only such lambdas, it
// is an error type, and not reported as Nothing.
fun m2(t: Int) = when (t) { // ERROR return type 'Nothing' needs to be specified explicitly
    1 -> { rs, column -> rs.toString() } // ERROR cannot infer a type for this parameter
    else -> error("")
}
fun m3(b: Boolean) = if (b) { x -> x } else TODO() // ERROR return type 'Nothing'
fun n1(b: Boolean) = if (b) { x -> x } else { y -> y } // ERROR cannot infer a type for this parameter
fun n2(t: Int) = when (t) { 1 -> { x -> x }; else -> 1 } // ERROR cannot infer a type for this parameter
fun n4(t: Int) = when (t) { 1 -> { x: Int -> x }; else -> error("") }
fun n5(t: Int) = when (t) { 1 -> { -> 1 }; else -> error("") }

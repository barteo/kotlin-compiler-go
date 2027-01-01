package c

// The classes that the copies of Lib.kt's inline functions regenerate
// are of Lib.kt, with SMAPs that map the lines of this file's lambdas.
class K {
    fun go(): List<Any> {
        val a = captureNothing()
        val c = lambdaOf { 1 }
        val e = reifiedLambda<String>()
        val f = samOf { 2 }
        val t = twice { "t" }
        val tl = twiceLambda { 4 }
        val m = mixed { 5 }
        val o = objWithLambda { 6 }
        return listOf(a, c, e, f, t, tl, m, o)
    }
}

fun main() {
    for (x in K().go()) println(x.javaClass.name)
    println(usePriv())
}

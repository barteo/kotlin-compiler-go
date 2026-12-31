package spread

fun vs(vararg xs: String?) = xs.size
fun <T> v(vararg xs: T) = xs.size
fun vi(vararg xs: Int) = xs.size
fun vu(vararg xs: UInt) = xs.size
fun vl(vararg xs: Long) = xs.size
fun vc(vararg xs: Char) = xs.size

fun one(a: Array<String>) = vs(*a)
fun oneI(a: IntArray) = vi(*a)
fun oneU(a: UIntArray) = vu(*a)
fun mixed(a: Array<String>, b: Array<String>) = vs("x", *a, "y", *b)
fun mixedI(a: IntArray) = vi(1, *a, 2)
fun mixedU(a: UIntArray) = vu(1u, *a)
fun mixedL(a: LongArray) = vl(1L, *a)
fun mixedC(a: CharArray) = vc('c', *a)
fun two(a: Array<String>, b: Array<String>) = vs(*a, *b)
fun generic(a: Array<Any>) = v(*a)
fun projected(a: Array<out String>) = vs(*a)
fun forwarded(vararg x: String) = vs(*x)
fun javaVarargs(f: String, a: Array<Any?>) = String.format(f, *a)
fun intoArrayOf(a: Array<String>) = arrayOf(*a)
fun intoIntArrayOf(a: IntArray) = intArrayOf(*a, 3)

// Fresh arrays are passed without a copy, emptyArray() is copied.
fun fresh() = vs(*arrayOf("a", "b"))
fun freshI() = vi(*intArrayOf(1))
fun freshNulls() = vs(*arrayOfNulls(2))
fun freshSized() = vi(*IntArray(2))
fun freshInit() = vs(*Array(2) { "" })
fun empty() = vs(*emptyArray())

fun f(i: Int) = i * 2
fun g(i: Int) = "s$i"
class K { fun m(i: Int) = i }

// Array(n, ::f) and Array(n) { } are inlined, the index not boxed.
fun ref() = Array(3, ::g)
fun refI() = IntArray(3, ::f)
fun bound(k: K) = IntArray(2, k::m)
fun lambda() = Array(2) { it.toString() }
fun lambdaI() = IntArray(3) { it * 2 }
fun list(a: Array<String>) = listOf(*a)
fun listMixed(a: Array<String>) = listOf("x", *a)

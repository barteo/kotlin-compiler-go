// kotlinc: -Xexplicit-context-arguments
// Context arguments passed by name (ExplicitContextArguments), evaluated
// in the order written, after the receiver.

var log = ""
fun <T> t(name: String, v: T): T { log += "$name;"; return v }
fun flush(): String = log.also { log = "" }

context(c: Int)
fun f1(v: String) = "f1 $c $v"

context(c1: Int, c2: Int)
fun f2(v: String, d: Int = 7) = "f2 $c1 $c2 $v $d"

context(c: Int)
fun Double.ext(v1: String, v2: String) = "ext $this $c $v1 $v2"

context(s: String)
fun withVararg(vararg xs: Int) = "vararg $s ${xs.toList()}"

context(t: T)
fun <T> generic(): T = t

context(f: () -> String)
fun lambda() = f()

fun interface Fun { fun invoke(): String }
context(f: Fun)
fun sam() = f.invoke()

class Box(val name: String) {
    context(c: Int)
    fun member(v: String) = "member $name $c $v"
}

context(c: String)
inline fun inl(v: String) = "inline $c $v"

context(s: String)
fun overload() = "contextual"
fun overload(s: CharSequence) = "regular"

fun main() {
    println(f1(c = t("c", 1), v = t("v", "a")) + " " + flush())
    println(f1(t("v", "a"), c = t("c", 1)) + " " + flush())
    println(f2(c2 = t("c2", 2), v = t("v", "b"), c1 = t("c1", 1)) + " " + flush())
    println(f2(t("v", "b"), c1 = t("c1", 1), c2 = t("c2", 2), d = t("d", 3)) + " " + flush())
    println(t("r", 0.5).ext(v2 = t("v2", "y"), c = t("c", 3), v1 = t("v1", "x")) + " " + flush())
    val d: Double? = t("r", 1.5)
    println(d?.ext(c = t("c", 4), v1 = t("v1", "x"), v2 = t("v2", "y")) + " " + flush())
    println(withVararg(1, 2, s = t("s", "z")) + " " + flush())
    with(5) {
        println(f2(c2 = t("c2", 6), v = "c") + " " + flush())
    }
    println(Box(t("box", "B")).member(v = t("v", "m"), c = t("c", 9)) + " " + flush())
    val s: String = generic(t = "generic")
    val l: Long = generic<Long>(t = 1)
    println("$s $l")
    println(lambda(f = { "lambda" }))
    println(sam(f = { "sam" }))
    println(inl(c = "x", v = "y"))
    println(overload(s = "s"))
}

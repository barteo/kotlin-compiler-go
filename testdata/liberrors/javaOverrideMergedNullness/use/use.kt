// A Java method's parameter annotated otherwise than that of a method it
// overrides is a platform type, and so is its result annotated nullable
// where the overridden method's isn't null.
import p.KotlinSub
import p.Sub

fun use(s: Sub) {
    s.f(null)
    s.k(null)
    s.j(null)
    s.n(null)
    val a: String = s.g()
    val b: String = s.h()
    val c: Int = s.h() // ERROR inferred type is String but Int was expected
}

fun useKotlin(s: KotlinSub) {
    s.f(null)
    s.k(null)
    val a: String = s.g()
}

abstract class Either : Sub() {
    override fun k(x: String): String = x
    override fun f(x: String?): String = ""
}

abstract class Or : Sub() {
    override fun k(x: String?): String = ""
    override fun f(x: String): String = x
}

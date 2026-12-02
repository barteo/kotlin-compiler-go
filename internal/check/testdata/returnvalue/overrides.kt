package o
interface I { @IgnorableReturnValue fun f(): Int; @IgnorableReturnValue fun u(); @IgnorableReturnValue fun q(): Int }
open class B { @IgnorableReturnValue open fun g(): String = "" }
@MustUseReturnValues
class C : B(), I {
    override fun f(): Int = 1 // OVERRIDING_IGNORABLE_WITH_MUST_USE
    override fun u() {}
    override fun g(): String = "x" // OVERRIDING_IGNORABLE_WITH_MUST_USE
    override fun q(): Int = 1 // OVERRIDING_IGNORABLE_WITH_MUST_USE
}
class D : I { override fun f() = 2; override fun u() {}; override fun q() = 1 }
@MustUseReturnValues
class E2 : I { @IgnorableReturnValue override fun f() = 2; override fun u() {}; override fun q() = 1 } // OVERRIDING_IGNORABLE_WITH_MUST_USE
fun x(): Int {
    fun l() = 1
    return l()
}

// The warnings kotlinc 2.5.0-RC2 reports of this file with -Xreturn-value-checker=check,
// as TestReturnValueChecker reads them: each line ends with a comment naming them;
// those prefixed full: only with -Xreturn-value-checker=full.

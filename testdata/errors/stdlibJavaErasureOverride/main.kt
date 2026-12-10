// A Java method that overrides another by its parameters' erasures, as
// B's foo(Object, List) does A's generic foo of a raw A, implements it, or
// is the abstract member a class must implement.
class E : D(), B {
    override fun foo(x: Any, y: List<Any?>): String = ""
    override fun bar(x: CharSequence?, y: List<*>?): String = ""
}

class E2 : B { // ERROR does not implement abstract member
    override fun foo(x: Any, y: List<String?>): String = "" // ERROR overrides nothing
}

class F : D()

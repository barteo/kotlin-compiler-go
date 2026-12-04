// A class that delegates an interface whose property overrides another
// with a narrower type has the bridge of the erased getter, which callers
// through the overridden property call: here it overrides the superclass's
// call of the body that the interface's property overrides.

interface AnyResult {
    val result: Any get() = "Fail"
}

interface StrResult : AnyResult {
    override val result: String get() = "OK"
}

class StrImpl : StrResult

abstract class AnyImpl : AnyResult

class Delegating(d: StrResult) : AnyImpl(), StrResult by d

interface Holder<T> {
    var item: T
}

interface StrHolder : Holder<String>

class StrBox : StrHolder {
    override var item: String = "Fail"
}

class DelegatingHolder(d: StrHolder) : StrHolder by d

fun main() {
    println((Delegating(StrImpl()) as AnyResult).result)
    println(Delegating(StrImpl()).result.length)
    val h = DelegatingHolder(StrBox())
    (h as Holder<String>).item = "OK"
    println(h.item)
}

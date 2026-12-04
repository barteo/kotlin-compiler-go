@file:OptIn(kotlin.contracts.ExperimentalContracts::class, kotlin.contracts.ExperimentalExtendedContracts::class)
import kotlin.contracts.*

val String?.present: Boolean
    get() {
        contract { returns(true) implies (this@present != null) }
        return this != null
    }
var Any?.text: String?
    get() = null
    set(v) {
        contract { returns() implies (v != null) }
    }
class Box(val v: Any?) {
    val isStr: Boolean
        get() {
            contract { returns(true) implies (this@Box is Box) }
            return true
        }
}
sealed class St
class Err(val m: String) : St()
context(s: St)
val isErr: Boolean
    get() {
        contract { returns(true) implies (s is Err) }
        return s is Err
    }
context(s: St)
fun msg() = if (isErr) s.m else ""
val <T> T?.erasedCheck: Boolean
    get() {
        contract { returns() implies (this@erasedCheck is List<T>) }
        return true
    }
fun t(x: String?, y: String?, o: Any?, z: Any?) {
    if (x.present) x.length
    o.text = y
    y.length
    if (z.erasedCheck) z.size
    if (x.present) else x.length // UNSAFE_CALL
}

var setTop: (() -> Unit)?
    get() = null
    set(value) {
        contract { returns() implies (value != null) }
        value!!.invoke()
    }
class SetHost {
    var setM: (() -> Unit)?
        get() = null
        set(value) {
            contract { returns() implies (value != null) }
            value!!.invoke()
        }
    fun test(f: (() -> Unit)?) {
        setM = f
        f()
    }
}
fun setTopTest(f: (() -> Unit)?) {
    setTop = f
    f()
}

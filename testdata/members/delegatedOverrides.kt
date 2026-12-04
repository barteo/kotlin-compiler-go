// The bridges of the members that class delegation implements, for those
// that the delegated interface's members override with other JVM
// descriptors (TestMembers).
package delegated

interface DlAnyResult {
    val result: Any get() = "Fail"
}

interface DlStrResult : DlAnyResult {
    override val result: String get() = "OK"
}

class DlStrImpl : DlStrResult

class DlDelegating(d: DlStrResult) : DlStrResult by d

abstract class DlAnyImpl : DlAnyResult

class DlDelegatingSub(d: DlStrResult) : DlAnyImpl(), DlStrResult by d

interface DlAnyFun {
    fun result(): Any = "Fail"
}

interface DlStrFun : DlAnyFun {
    override fun result(): String = "OK"
}

class DlStrFunImpl : DlStrFun

class DlDelegatingFun(d: DlStrFun) : DlStrFun by d

interface DlHolder<T> {
    var item: T
}

interface DlStrHolder : DlHolder<String>

class DlDelegatingHolder(d: DlStrHolder) : DlStrHolder by d

// The less visible types and declarations an inline function's copies
// would use (ForbidExposingLessVisibleTypesInInline, KTLC-283).

private interface Private

fun <T> ignore() {}

internal inline fun typeArgs() {
    ignore<Private>() // ERROR 'private-in-file' type 'Private' is accessed from 'internal' inline declaration
    Private::class // ERROR 'private-in-file' type 'Private' is accessed from 'internal' inline declaration
}

private fun <T : Private> bounded(arg: () -> T) {}

internal inline fun bound() {
    bounded { null!! } // ERROR the signature of 'fun bounded(arg: () -> T): Unit' contains 'private-in-file' type 'Private'
}

open class C {
    protected class Protected

    internal inline fun check(arg: Any): Boolean = arg is Protected // ERROR 'protected' type 'C.Protected' is accessed from 'internal' inline declaration

    protected inline fun own(arg: Any): Boolean = arg is Protected // its own class's subclasses see it
}

class D : C() {
    protected inline fun sub(arg: Any): Boolean = arg is Protected
}

private fun f() {}
private val p = 1
private val String.privateVal: String
    get() = this

class E {
    protected fun protectedF() {}

    internal inline fun refs() {
        ::f // ERROR a callable reference to 'private-in-class' declaration 'f' is accessed from 'internal' inline declaration
        ::p // ERROR a callable reference to 'private-in-class' declaration 'p'
        String::privateVal // ERROR a callable reference to 'private-in-class' declaration 'privateVal'
        ::protectedF // ERROR a callable reference to 'protected' declaration 'protectedF'
    }
}

class F private constructor() {
    internal inline fun ctor() = ::F // ERROR a callable reference to 'private-in-class' declaration 'constructor'
}

class G {
    private companion object {
        fun foo() {}
    }

    inline fun publicUse() {
        Companion // ERROR public-API inline function cannot access non-public-API companion object 'Companion'
    }

    internal inline fun internalUse() {
        foo() // ERROR non-private inline function 'fun internalUse(): Unit' cannot access members of private class
    }
}

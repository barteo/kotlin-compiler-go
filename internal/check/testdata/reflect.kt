// The warnings of uses of kotlin.reflect that need kotlin-reflect, which
// isn't on the class path, below, as TestWarningsReflection reads them:
// each line ends with a comment naming the warnings it reports, if any.
// They follow kotlinc 2.5.0's AbstractFirReflectionApiCallChecker and
// the test noReflectionInClassPath.kt of its diagnostics tests.
@file:Suppress("UNUSED_PARAMETER", "UNUSED_EXPRESSION")

import kotlin.reflect.*

class Foo(val prop: Any) {
    fun func() {}
}

fun refs() {
    Foo::prop.getter // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    Foo::class.members // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    Foo::class.simpleName // RETURN_VALUE_NOT_USED
    Foo::prop.getter(Foo(42)) // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    (Foo::func).invoke(Foo(""))
    Foo::func.name // RETURN_VALUE_NOT_USED
}

fun <T : Any> kclass(k: KClass<*>, kt: KClass<T>) {
    k.simpleName // RETURN_VALUE_NOT_USED
    k.qualifiedName // RETURN_VALUE_NOT_USED
    k.isInstance(42) // RETURN_VALUE_NOT_USED
    k.constructors // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    k.isData // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    k.annotations // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    k == kt // RETURN_VALUE_NOT_USED
    k.hashCode() // RETURN_VALUE_NOT_USED
    k.toString() // RETURN_VALUE_NOT_USED
}

fun props(p: KProperty0<Int>, m: KMutableProperty0<String>, q: KProperty1<String, Int>, f: KFunction<String>) {
    p.get() // RETURN_VALUE_NOT_USED
    m.set("")
    q.get("") // RETURN_VALUE_NOT_USED
    f.name // RETURN_VALUE_NOT_USED
    f.call() // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    q.returnType // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
}

fun ktype(t: KType) {
    t.classifier // RETURN_VALUE_NOT_USED
    t.arguments // RETURN_VALUE_NOT_USED
    t.annotations // RETURN_VALUE_NOT_USED
    KTypeProjection.covariant(t) // RETURN_VALUE_NOT_USED
}

fun <T : KClass<*>> bounded(t: T, x: CharSequence) {
    t.members // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    if (x is KClass<*>) {
        x.members // NO_REFLECTION_IN_CLASS_PATH RETURN_VALUE_NOT_USED
    }
}

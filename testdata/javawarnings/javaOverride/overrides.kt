// A Kotlin override of a Java method must have the types that the
// nullability Java annotations only warn by allows: kotlinc's
// WRONG_TYPE_FOR_JAVA_OVERRIDE, on its override keyword.

abstract class Bare<T> : Provider<T> {
    override fun get(): T = null!! // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun set(x: T) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun getSet(x: T & Any): T = x // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
}

abstract class NotNull<T> : Provider<T> {
    override fun get(): T & Any = null!!
    override fun set(x: T & Any) {}
    override fun getSet(x: T & Any): T & Any = x
}

abstract class Bounded<T : Any> : Provider<T> {
    override fun get(): T = null!!
    override fun set(x: T) {}
}

class Strings : Provider<String> {
    override fun get(): String = ""
    override fun set(x: String?) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun getSet(x: String): String? = x // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
}

class Sinks : Sink {
    override fun put(x: String) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
}

class NullableSinks : Sink {
    override fun put(x: String?) {}
}

abstract class KotlinImpl<T> : JavaImpl<T>() {
    override fun get(): T & Any = null!!
}

// Only the methods an override overrides directly: Bare's here.
abstract class BareAgain<T> : Bare<T>() {
    override fun get(): T = null!!
}

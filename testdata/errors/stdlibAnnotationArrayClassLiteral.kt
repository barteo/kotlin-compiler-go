import kotlin.reflect.KClass

annotation class AnnArray(val a: Array<KClass<*>>)

@AnnArray(arrayOf(String::class, Array<String>::class, Array<Array<Int>>::class))
fun ok() {}

inline val <reified T> T.test
    get() = @AnnArray(arrayOf( // ERROR only 'const val' can be used in constant expressions
        T::class, // ERROR type parameter in class literal is deprecated
        Array<T>::class, // ERROR type parameter in class literal is deprecated
        Array<Array<T>>::class // ERROR type parameter in class literal is deprecated
    )) object {}

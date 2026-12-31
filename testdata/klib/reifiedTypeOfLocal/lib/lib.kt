// typeOf<T>() kept in a local of a library inline function, whose body
// has an aconst_null placeholder for the KType: a copy's local is the
// KType, not null.
package lib

import kotlin.reflect.KType
import kotlin.reflect.typeOf

inline fun <reified T : Any> describe(): String {
    val type: KType? = typeOf<T>()
    if (type == null) throw IllegalStateException()
    return "${type.classifier == T::class} ${type.arguments.size} ${type.isMarkedNullable}"
}

inline fun <reified T> nullable(): Boolean {
    val type = typeOf<T?>()
    return type.isMarkedNullable
}

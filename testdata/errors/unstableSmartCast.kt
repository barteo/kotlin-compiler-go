// A check of a property that can change doesn't smart cast it: K2
// reports the smart cast it would need as impossible.
open class Box(open val v: Any?, var w: String?) {
    val custom: Any? get() = v
}

fun cast(b: Box): Int {
    b.v as String
    return b.v.length // ERROR smart cast to 'String' is impossible
}

fun notNull(b: Box): Int {
    if (b.w != null) return b.w.length // ERROR smart cast to 'String' is impossible
    return 0
}

fun isCheck(b: Box): Int {
    if (b.custom is String) return b.custom.length // ERROR smart cast to 'String' is impossible
    return 0
}

fun safeChain(b: Box?): Int {
    if (b?.w?.length != null) return b.w.length // ERROR smart cast to 'String' is impossible
    return 0
}

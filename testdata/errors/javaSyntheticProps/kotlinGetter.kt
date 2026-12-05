abstract class KotlinGetterImpl : KotlinGetterSide {
    override fun getSome(): String = ""
}

fun kotlinGetter(k: KotlinGetterImpl) {
    k.some = ""
    k.some = 1 // ERROR type mismatch
}

// A Java override of the getter with a narrower type gives the property
// its type too.
fun javaGetter(o: NarrowSub) {
    o.something = ""
    o.setSomething(1)
    o.something = 1 // ERROR type mismatch
    o.something += "1"
}

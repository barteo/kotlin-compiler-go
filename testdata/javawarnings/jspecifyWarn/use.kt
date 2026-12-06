// kotlinc: -Xjspecify-annotations=warn
// jSpecify's nullability annotations at report level warn, as kotlinc's
// -Xjspecify-annotations=warn: as Chromium's, only warnings.
import marked.InPackage

fun use(a: A<String>, a1: A<String?>) {
    a.foo("", null)?.length
    a.foo("", null).length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.foo(null, "").length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.field?.length
    a.field.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.bar().length
    a.baz("").length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.baz("")?.length
    a1.baz("")!!.length
    a.arrayOfNullable().size
    a.nullableArray().size // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.take(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

class CorrectOverride : MarkedInterface {
    override fun produce(): String = ""
    override fun consume(arg: String) {}
}

class IncorrectOverride : MarkedInterface {
    override fun produce(): String? = null // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun consume(arg: String?) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
}

fun markedClass(m: MarkedClass) {
    m.field.length
    m.produce().length
    m.consume(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m.produceNullable()?.length
    m.produceNullable().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m.unspecified().length
    m.consumeUnspecified(null)
    MarkedClass(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m.unmarkedProduce().length
    m.unmarkedConsume(null)
    MarkedClass.Nested().consume(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun markedPackage() {
    InPackage.produce().length
    InPackage.consume(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun lookup(l: MarkedClass.Lookup) = l["key"]?.length

fun color(): Int = when (Color.nullable()) { // WARNING UNEXHAUSTIVE_WHEN_BASED_ON_JAVA_ANNOTATIONS
    Color.RED -> 1
    Color.GREEN -> 2
}

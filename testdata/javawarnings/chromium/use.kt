// Chromium's nullability annotations, which kotlinc 2.5 reads as
// jSpecify's but, before Kotlin 2.7, only warns by (KT-88415).
import org.chromium.base.Callback
import org.chromium.base.CommandLine

fun use(a: A<String>, a1: A<String?>) {
    a.foo("", null)?.length
    a.foo("", null).length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.foo(null, "").length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.field?.length
    a.field.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.bar().length
    a.baz("").length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.baz("")?.length
    a.baz(null).length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a1.baz("")!!.length
    a1.baz(null)!!.length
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
    MarkedClass(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m.unmarkedProduce().length
    m.unmarkedConsume(null)
    m.array().size
    MarkedClass.Nested().consume(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun markedMembers(m: MarkedMembers) {
    m.markedProduce().length
    m.markedConsume(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m.unannotatedProduce().length
    m.unannotatedConsume(null)
    MarkedMembers(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun commandLine() {
    val commandLine = CommandLine.getInstance()
    commandLine.hasSwitch("enable-features")
    commandLine.hasSwitch(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    commandLine.getSwitchValue("enable-features")?.length
    commandLine.getSwitchValue("enable-features").length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    commandLine.getSwitchValue("enable-features", "default").length
    commandLine.appendSwitchWithValue("enable-features", null)
    commandLine.appendSwitchWithValue(null, null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    CommandLine.init(null)
}

fun callbacks(nullableCallback: Callback<String?>) {
    nullableCallback.onResult("")
    nullableCallback.onResult(null)
    Callback.runNullSafe(null, "")
    Callback.runNullSafe(nullableCallback, null)
}

class KotlinCallback : Callback<String> {
    override fun onResult(result: String) {}
}

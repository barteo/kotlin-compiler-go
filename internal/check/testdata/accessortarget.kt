// The warnings kotlinc 2.5.0 reports of annotations on the accessors of
// member properties that get none, as TestWarningsAccessorTargets reads
// them: each line ends with a comment naming the warnings it reports, if
// any. A private property's default accessors, and a const or @JvmField
// property's, aren't written; SOURCE-retention annotations aren't either.
import kotlin.reflect.KProperty

annotation class Ann

@Retention(AnnotationRetention.SOURCE)
annotation class Src

class Delegate {
    operator fun getValue(thisRef: Any?, prop: KProperty<*>): String = prop.name
}

class Holder(
    @get:Ann private val a: Int, // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
    @get:Ann val b: Int,
) {
    @get:Ann private val c = "" // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
    @set:Ann private var d = "" // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
    @setparam:Ann private var e = "" // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
    @get:Ann internal val f = ""
    @get:Src private val g = ""
    private val h = ""
        @Ann get // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
    @get:Ann private val i: String
        get() = ""
    @get:Ann private val j by Delegate()
    @get:Ann private lateinit var k: String // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
    @get:Ann @set:Ann private var l: String = "" // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
        get() = field

    companion object {
        @get:Ann const val M = "" // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
        @JvmField @get:Ann val n = "" // ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR
        @JvmStatic @get:Ann val o = ""
    }

    fun use() = a + c.length + d.length + e.length + g.length + h.length + i.length + j.length + k.length + l.length
}

@get:Ann private val top = ""

fun useTop() = top

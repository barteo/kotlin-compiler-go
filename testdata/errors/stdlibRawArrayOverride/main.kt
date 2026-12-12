// A raw type's members take the erasures of raw types nested in arrays,
// as kotlinc's: List<Double[]>[][] of a raw A is Array<Array<List<*>>>.
import java.util.*

class B1 : RawADerived() {
    override fun foo(x: CharSequence, y: Map<Any?, Any?>, z: HashMap<Any, Any>): A<*> = null!!
    override fun bar(d: Array<Array<List<*>>>) {}
}

class B2 : RawADerived() {
    override fun foo(x: CharSequence?, y: MutableMap<Any?, Any?>, z: HashMap<Any?, Any?>): A<String> = null!!
    override fun bar(d: Array<Array<MutableList<*>>>) {}
}

class B3 : RawADerived() {
    override fun foo(x: CharSequence, y: Map<Any?, Any>, z: HashMap<Any, Any>): A<*> = null!! // ERROR overrides nothing
}

class B4 : RawADerived() {
    override fun bar(d: Array<Array<MutableList<Array<Double>>>>) {} // ERROR overrides nothing
}

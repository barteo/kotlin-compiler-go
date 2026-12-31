// The types inside those of a null-marked Java method's result and
// parameters: an override's result must be a subtype of the method's,
// and its parameters' types the same, a Java collection being both the
// mutable collection and the read-only one, and a Java array's elements
// both invariant and out.
class BadNested : NestedMarked {
    override fun produce(): List<String?> = listOf() // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun consume(arg: List<String?>) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun produceN(): List<String> = listOf()
    override fun consumeN(arg: List<String>) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun deep(): Map<String, List<String?>> = mapOf() // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun arr(): Array<String?> = arrayOf() // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun arrIn(a: Array<String?>) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun wild(): List<String?> = listOf() // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
}

class GoodNested : NestedMarked {
    override fun produce(): List<String> = listOf()
    override fun consume(arg: List<String>) {}
    override fun produceN(): List<String?> = listOf()
    override fun consumeN(arg: List<String?>) {}
    override fun deep(): Map<String, List<String>> = mapOf()
    override fun arr(): Array<String> = arrayOf()
    override fun arrIn(a: Array<String>) {}
    override fun wild(): List<String> = listOf()
}

class MutableNested : NestedMarked {
    override fun produce(): MutableList<String?> = mutableListOf() // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun consume(arg: MutableList<String>) {}
    override fun produceN(): ArrayList<String> = arrayListOf()
    override fun consumeN(arg: MutableList<String?>) {}
    override fun deep(): Map<String, List<String>> = mapOf()
    override fun arr(): Array<String> = arrayOf()
    override fun arrIn(a: Array<String>) {}
    override fun wild(): List<String> = listOf()
}

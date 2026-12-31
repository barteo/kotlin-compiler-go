// kotlinc: -Xjspecify-annotations=warn
// The nullability, for warnings, of the values that generic calls take
// in, the elements of a List<@Nullable String> of null-marked code at
// jSpecify's warn level, or a RecentlyNullable value: K2 infers a type
// parameter with the attribute of the one value that gives it, or of the
// receiver's type's invariant argument that fixes it.
fun <T> id(t: T): T = t

fun elements() {
    M.nullables().first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().single().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().elementAt(0).length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().reversed()[0].length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().subList(0, 1)[0].length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().iterator().next().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().withIndex().first().value.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().zip(M.strings()).first().first.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().zip(M.strings()).first().second.length
    M.map().values.first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.map().keys.first().length
    M.map().entries.first().value.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.map().entries.first().key.length
    M.arr().first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().filterNotNull().first().length
    M.nullables().first().orEmpty().length
    M.strings().first().length
}

fun lambdas() {
    M.nullables().forEach { it.length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().onEach { it.length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().filter { it.isEmpty() } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.map().forEach { e -> e.value.length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.map().map { it.value }.first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.map().map { it.key }.first().length
    M.map().mapValues { it.value }.values.first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.map().mapValues { "" }.values.first().length
    M.nullables().map { it ?: "" }.first().length
    M.nullables().let { it.first().length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().let { it }.first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    with(M.nullables()) { first().length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.nullables().run { first().length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    run { M.nullables() }.first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    with(M.strings()) { first().length }
}

fun loops() {
    for (s in M.nullables()) s.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    for (s in M.arr()) s.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    for (s in M.strings()) s.length
}

fun sources() {
    // The other value that gives T, or the lambda's result, has none.
    M.nullables().getOrElse(0) { "" }.length
    M.map().getOrElse("a") { "" }.length
    // MutableMap's invariant V fixes it.
    M.map().getOrPut("a") { "" }.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    // Comparator<in T> doesn't give it.
    M.nullables().sortedWith(compareBy { it }).first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val x = M.nullables().first()
    id(x).length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    listOf(x).first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    mutableListOf(x).first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    arrayOf(x).first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    listOf(x, "a").first().length
    id(J.nullable()).length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().let { it }.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().also { }.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val p = J.nullable() to 1
    p.first.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().ifEmpty { "x" }
    val v = listOf(J.nullable())
    v.first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun delegates() {
    val d by lazy { J.nullable() }
    d.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val e by lazy { M.nullables() }
    e.first().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val s: String = run { J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val t: String = id(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val u: String = listOf(J.nullable(), "").first()
}

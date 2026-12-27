// The annotations of primary constructor parameters, which kotlinc writes
// on the constructor and copies on a data class's copy and a value class's
// constructor-impl and box constructor (TestParamAnnotations).
package pa

@Retention(AnnotationRetention.RUNTIME)
annotation class Visible(val v: String = "")

@Retention(AnnotationRetention.BINARY)
annotation class Binary

@Target(AnnotationTarget.VALUE_PARAMETER, AnnotationTarget.PROPERTY, AnnotationTarget.FIELD)
@Retention(AnnotationRetention.RUNTIME)
annotation class AnyTarget

@Target(AnnotationTarget.PROPERTY, AnnotationTarget.FIELD)
@Retention(AnnotationRetention.RUNTIME)
annotation class NoParam

data class Data(
    @Visible("x") val x: Int,
    @param:Binary val y: String,
    @property:AnyTarget val z: Long,
    @field:AnyTarget val w: Int?,
    @AnyTarget @Binary val u: List<String>,
    @NoParam val n: Double,
)

data class Private private constructor(@Visible("p") val p: String)

@JvmInline
value class Value(@Visible("v") @AnyTarget @Binary val s: String) {
    constructor(@Visible("secondary") n: Int) : this(n.toString())
}

@JvmInline
value class PrivateValue private constructor(@Visible val i: Int)

data object Obj

// The warnings kotlinc 2.5.0 reports of RUNTIME-retention annotations on
// lambdas compiled to invokedynamic, whose objects don't keep them, as
// TestWarningsIndyLambdas reads them: each line ends with a comment
// naming the warnings it reports, if any.
@Target(AnnotationTarget.FUNCTION)
@Retention(AnnotationRetention.RUNTIME)
annotation class Rt

@Target(AnnotationTarget.FUNCTION)
@Retention(AnnotationRetention.BINARY)
annotation class Bin

annotation class Plain

@Target(AnnotationTarget.FUNCTION, AnnotationTarget.EXPRESSION)
@Retention(AnnotationRetention.SOURCE)
annotation class Src

inline fun inlined(f: () -> Unit) = f()
@Suppress("NOTHING_TO_INLINE")
inline fun notInlined(noinline f: () -> Unit) = f

val lambda = @Rt {} // RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED
val anonymous = @Rt fun() {} // RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED
val plain = @Plain fun() {} // RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED
val binary = @Bin {}
val serializable = @JvmSerializableLambda @Rt {}
val suspending: suspend () -> Unit = @Rt {}

fun use() {
    notInlined(@Rt {}) // RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED
    inlined(@Src fun() {})
}

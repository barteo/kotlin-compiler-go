// kotlinc: -Xnullability-annotations=@javax.annotation:warn,@org.jetbrains.annotations:ignore,@androidx.annotation.RecentlyNullable:strict
// -Xnullability-annotations sets the report levels of annotations by
// class or package: JSR-305's annotations of javax.annotation only warn,
// JetBrains' are ignored, and androidx's RecentlyNullable makes types,
// while its RecentlyNonNull keeps its own level, warn.
fun use(a: A) {
    a.checkForNull().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.nonnull(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.jbNullable().length
    a.jbNotNull()?.length
    a.recentlyNullable().length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    a.recentlyNonNull()!!.length // WARNING UNNECESSARY_NOT_NULL_ASSERTION
}

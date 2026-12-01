// Spring's @NonNullApi and @NonNullFields, defaults on its packages, and
// its @Nullable, a nickname, which wins over them.
import spr.Bean

fun use(b: Bean, n: String?) {
    b.name.length
    b.name!!.length // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    b.nickname.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.find("", null).length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.find(n, n) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.name = n // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.setName(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.all()?.size // WARNING UNNECESSARY_SAFE_CALL
    b.all().size
}

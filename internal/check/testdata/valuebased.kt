// The warnings kotlinc 2.5.0 reports of operations that rely on the
// identity of a value type (a primitive, a value class or a Java class
// annotated @jdk.internal.ValueBased), as TestWarningsValueBased reads
// them: each line ends with a comment naming the warnings it reports, if
// any.
import java.lang.ref.WeakReference
import java.time.LocalDate
import java.util.IdentityHashMap
import java.util.Optional
import java.util.WeakHashMap

@JvmInline
value class Meters(val m: Int)

typealias Day = LocalDate

fun locks(d: LocalDate, a: Day, o: Optional<String>, s: String) {
    synchronized(d) {} // SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS
    synchronized(a) {} // SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS
    synchronized(o) {} // SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS
    synchronized(LocalDate.MIN) {} // SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS
    synchronized(Integer.valueOf(1)) {} // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    synchronized(s) {}
    @Suppress("SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS")
    synchronized(d) {}
}

fun <T> calls(i: Int, n: Int?, d: LocalDate?, m: Meters, s: String, t: T) {
    System.identityHashCode(i) // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    System.identityHashCode(d) // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    System.identityHashCode(s)
    System.identityHashCode(t)
    WeakReference(n) // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    WeakReference(m) // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    WeakReference(s)
    WeakHashMap<Int, String>() // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    IdentityHashMap<LocalDate, String>() // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    IdentityHashMap<String, Int>()
    val inferred: Map<Meters, Any> = WeakHashMap() // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
}

fun comparisons(d: LocalDate, e: LocalDate?, s: Any) = listOf(
    d === e, // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    d !== s, // IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE
    e === null,
    d as Any === s,
    d == e,
)

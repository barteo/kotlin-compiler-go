// kotlinc: -XXLanguage:+RichErrors -Xallow-kotlin-package
// Rich errors (KT-68296), as kotlinc's -XXLanguage:+RichErrors: error
// classes and objects extend kotlin.RichError, and a union type
// T | E1 | E2 holds a value of T or of one of the errors.
error class NotFound
error object Timeout
error class Failed(val reason: String)

error interface I // ERROR modifier 'error' is not applicable
error fun f() {} // ERROR modifier 'error' is not applicable
open class Base
error class WithSuper : Base() // ERROR Error class cannot have any explicit supertypes
error class Generic<T> // ERROR Error class cannot have type parameters
class Plain : RichError() // ERROR Non-error class cannot extend 'RichError'
class Marked : NonError // ERROR 'NonError' cannot be used as explicit supertype

fun bad1(x: NotFound | String) {} // ERROR Non-error component must appear first
fun bad2(x: String | NotFound?) {} // ERROR Error component of union type cannot be nullable
fun bad3(x: NotFound | NotFound) {}

fun find(key: String): String | NotFound | Timeout = if (key.isEmpty()) NotFound() else key

fun use(r: String | NotFound | Timeout) {
    val n: Int | NotFound | Timeout = r|.length
    r.length // ERROR only safe (?.) or non-null asserted (!!.) calls
    val s: String = r // ERROR inferred type is String | NotFound | Timeout but String was expected
    val e: NotFound = r // ERROR inferred type is String | NotFound | Timeout but NotFound was expected
    val ok: String | NotFound | Timeout | Failed = r
    val x = ""|.length
}

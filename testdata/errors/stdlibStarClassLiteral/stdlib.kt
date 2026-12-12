// The simple name on a class literal's left side that star imports give
// several classes of is resolved as K2 resolves it, as an expression
// first: the class whose companion object is a value, B::class of q.B,
// or NONE_APPLICABLE if none is one, or OVERLOAD_RESOLUTION_AMBIGUITY if
// several are.
package r

import p.*
import q.*
import kotlin.reflect.KClass

annotation class Ann(val k: KClass<*>)

@Ann(A::class) fun g() {} // ERROR none of the following candidates is applicable
@Ann(B::class) fun h() {}

val k1: KClass<q.B> = B::class
val k2 = A::class // ERROR none of the following candidates is applicable
val k3: Class<q.B> = B::class.java

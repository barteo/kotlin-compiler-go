// The fields $$delegate_N of class delegation, which have the type of the
// delegate, as kotlinc's: a class, a type parameter, a generic class with
// its signature, an object expression's class.

package delegatefields

interface I { fun f(): Int }
open class Impl : I { override fun f() = 2 }
class A(b: Impl) : I by b
class B : I by object : I { override fun f() = 4 }
class E<T : I>(t: T) : I by t
class J(l: java.util.ArrayList<String>) : MutableList<String> by l
class M(c: Comparable<String>) : Comparable<String> by c
class N(s: String) : CharSequence by s
class O : I by Impl()

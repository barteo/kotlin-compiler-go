// Kotlin 2.5's inline value classes (ExplicitInlineValueClassesSyntax):
// inline and value together need no @JvmInline, which a value class
// still does, and the inline class's checks are a value class's.
inline value class A(val x: Int)
value inline class B(val x: String)

@JvmInline
inline value class New(val x: Int)

inline value class C(val x: Int, val y: String) // ERROR value class must have exactly one primary constructor parameter
abstract inline value class D // ERROR value class can be only final
inline value object E // ERROR modifier 'inline' is not applicable to 'object'
data inline value class F(val x: Int) // ERROR modifier 'data' is incompatible with 'inline'

@JvmInline // ERROR '@JvmInline' annotation is applicable only to value classes
inline class Old(val x: Int)

value class NoAnnotation(val x: Int) // ERROR value classes without '@JvmInline' annotation are not yet supported

fun f(vararg xs: A) {} // ERROR prohibited vararg parameter type 'A'

// Kotlin 2.5's inline value classes (ExplicitInlineValueClassesSyntax),
// without @JvmInline, which the class files still have: compiled apart,
// they are value classes to the program, whose box-impl calls they make.
inline value class A(val x: Int)

value inline class B(val s: String)

@JvmInline
inline value class W(val x: Long)

fun takeA(a: A): Int = a.x
fun takeB(b: B): String = b.s

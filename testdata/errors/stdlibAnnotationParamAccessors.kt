// An annotation parameter's accessors are the annotation interface's
// methods: they can't declare exceptions (THROWS_IN_ANNOTATION_ERROR), and
// no class's constructor property's accessor can be static
// (JVM_STATIC_NOT_IN_OBJECT_OR_COMPANION), as with Kotlin 2.5's
// ForbidJvmAnnotationsOnAnnotationParameters.
annotation class A(
    @get:JvmStatic val x: Int, // ERROR only members in named objects and companion objects can be annotated with '@JvmStatic'
    @get:Throws(Exception::class) val w: Int, // ERROR '@Throws' annotation cannot be used on annotation parameters
)

class B(@set:JvmStatic var x: Int) // ERROR only members in named objects and companion objects can be annotated with '@JvmStatic'

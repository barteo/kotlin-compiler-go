// An annotation type's supertype is kotlin.Annotation, which has only
// Any's members: java.lang.annotation.Annotation's annotationType() is
// unresolved on it, Kotlin's or Java's, as on a Java class that extends
// java.lang.annotation.Annotation, which Kotlin sees as kotlin.Annotation.
// A Kotlin class that names java.lang.annotation.Annotation as its
// supertype has its members.
import java.lang.annotation.Retention

annotation class K

abstract class Direct : java.lang.annotation.Annotation
abstract class ViaDirect : Direct()
interface ViaJava : ExtendsAnnotation

fun members(r: Retention, k: K, er: ExtendsRetention, ea: ExtendsAnnotation, vj: ViaJava, d: Direct, vd: ViaDirect) {
    r.annotationType() // ERROR unresolved reference: annotationType
    k.annotationType() // ERROR unresolved reference: annotationType
    er.annotationType() // ERROR unresolved reference: annotationType
    ea.annotationType() // ERROR unresolved reference: annotationType
    vj.annotationType() // ERROR unresolved reference: annotationType
    r::annotationType // ERROR unresolved reference: annotationType
    Retention::annotationType // ERROR unresolved reference: annotationType
    K::annotationType // ERROR unresolved reference: annotationType
    d.annotationType()
    vd.annotationType()
    (r as java.lang.annotation.Annotation).annotationType()
    (k as java.lang.annotation.Annotation).annotationType()
    r.equals(r)
    r.hashCode()
    r.toString()
    k.equals(k)
    k.hashCode()
    k.toString()
    ea.equals(ea)
    ea.hashCode()
    ea.toString()
}

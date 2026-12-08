// Instances of Java annotation interfaces, J(x), as kotlinc creates them:
// of a class that implements the annotation, whose constructor takes the
// value method first and the other methods in their order, with their
// AnnotationDefault values, equal to the JVM's instances.

import java.beans.JavaBean
import java.lang.annotation.ElementType
import java.lang.annotation.Repeatable
import java.lang.annotation.Retention
import java.lang.annotation.RetentionPolicy
import java.lang.annotation.Target

@JavaBean(description = "a bean", defaultProperty = "size")
class Bean

fun main() {
    val r = Retention(RetentionPolicy.RUNTIME)
    println(r.value)
    println((r as java.lang.annotation.Annotation).annotationType())
    println(r == Retention(RetentionPolicy.RUNTIME))
    println(r == Retention(RetentionPolicy.CLASS))
    println(r.hashCode() == Retention(RetentionPolicy.RUNTIME).hashCode())
    val t = Target(ElementType.TYPE, ElementType.FIELD)
    println(t.value.toList())
    println(Target().value.size)
    println(Target(value = arrayOf(ElementType.METHOD)).value.toList())
    val p = Repeatable(Target::class)
    println(p.value)
    println(p.value.java)
    val b = JavaBean(description = "a bean", defaultProperty = "size")
    println(b.description + " " + b.defaultProperty + " [" + b.defaultEventSet + "]")
    println(b == Bean::class.java.getAnnotation(JavaBean::class.java))
    println(Bean::class.java.getAnnotation(JavaBean::class.java) == b)
    println(b.hashCode() == Bean::class.java.getAnnotation(JavaBean::class.java).hashCode())
    println(JavaBean() == JavaBean(description = "", defaultProperty = "", defaultEventSet = ""))
    println(FunctionalInterface() == FunctionalInterface())
}

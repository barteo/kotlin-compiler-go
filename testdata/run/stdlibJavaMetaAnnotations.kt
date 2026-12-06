// The JVM meta-annotations of annotation classes: kotlinc writes
// java.lang.annotation.Documented, Retention and Target from Kotlin's
// @MustBeDocumented, retention and @Target, unless the class has the Java
// one itself; a class file with two is one the JVM rejects. Without
// Kotlin's @Retention, Java's gives the retention of its uses.
import java.lang.annotation.Documented
import java.lang.annotation.ElementType
import java.lang.annotation.RetentionPolicy

@java.lang.annotation.Retention(RetentionPolicy.RUNTIME) annotation class JRuntime
@java.lang.annotation.Retention(RetentionPolicy.CLASS) annotation class JClass
@java.lang.annotation.Retention(RetentionPolicy.SOURCE) annotation class JSource
@kotlin.annotation.Retention(AnnotationRetention.BINARY) @java.lang.annotation.Retention(RetentionPolicy.RUNTIME) annotation class KBinaryJRuntime
@kotlin.annotation.Retention(AnnotationRetention.RUNTIME) @java.lang.annotation.Retention(RetentionPolicy.SOURCE) annotation class KRuntimeJSource
@java.lang.annotation.Target(ElementType.METHOD) annotation class JTarget
@Target(AnnotationTarget.FUNCTION) @java.lang.annotation.Target(ElementType.METHOD) annotation class BothTarget
@kotlin.annotation.Target(AnnotationTarget.CLASS) annotation class QualifiedTarget
@Documented annotation class JDoc
@MustBeDocumented @Documented annotation class BothDoc
@kotlin.annotation.MustBeDocumented annotation class QualifiedDoc
@Target(AnnotationTarget.CLASS) @MustBeDocumented annotation class TargetDoc
annotation class Plain

@JRuntime @JClass @JSource @KBinaryJRuntime @KRuntimeJSource @QualifiedTarget @Plain class Use

fun describe(c: Class<*>) {
    val names = c.annotations.map { it.annotationClass.java.name }.sorted()
    val retention = c.getAnnotation(java.lang.annotation.Retention::class.java)?.value
    val target = c.getAnnotation(java.lang.annotation.Target::class.java)?.value?.toList()
    println("${c.simpleName}: $names retention=$retention target=$target")
}

fun main() {
    for (c in listOf(JRuntime::class, JClass::class, JSource::class, KBinaryJRuntime::class, KRuntimeJSource::class,
        JTarget::class, BothTarget::class, QualifiedTarget::class, JDoc::class, BothDoc::class, QualifiedDoc::class,
        TargetDoc::class, Plain::class)) {
        describe(c.java)
    }
    println("Use: " + Use::class.java.annotations.map { it.annotationClass.java.simpleName }.sorted())
}

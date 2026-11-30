// An annotation with the use-site target @receiver: goes to an
// extension's receiver parameter, which its class must allow, as
// kotlinc checks it.
@Target(AnnotationTarget.FILE)
annotation class FileOnly

@Target(AnnotationTarget.TYPE)
annotation class TypeOnly

annotation class Plain

fun @receiver:FileOnly Int.pain() {} // ERROR not applicable to target 'type usage' and use-site target '@receiver'
fun @receiver:TypeOnly Int.gain() {} // ERROR not applicable to target 'type usage' and use-site target '@receiver'
fun @receiver:Plain Int.fine() {}
val @receiver:FileOnly Int.prop: Int get() = 1 // ERROR use-site target '@receiver'
val @receiver:Plain Int.ok: Int get() = 1

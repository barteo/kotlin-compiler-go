package util

import kotlin.reflect.KClass

enum class Level { LOW, HIGH }

annotation class Mark(
    val id: Int,
    val name: String = "mark",
    val level: Level = Level.LOW,
    val kind: KClass<*> = Any::class,
    val tags: Array<String> = ["t"],
)

fun marksDemo() {
    val m = Marked()
    println("${m.mark.id} ${m.mark.name} ${m.mark.level} ${m.mark.tags.toList()} ${m.count}")
    println(m.marks.joinToString { "${it.id}:${it.name}:${it.level}:${it.tags.toList()}" })
    println(m.mark == Mark(1, level = Level.HIGH))
}

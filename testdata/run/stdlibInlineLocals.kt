// The standard library's inline functions, whose copies keep the body's
// locals in locals of the types the body's code gives them, as kotlinc's
// copies do, so that their loads need no casts (see TestInlineLocals).

import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

fun lengths(l: List<String>) = l.map { it.length }

fun nonEmpty(l: List<String>) = l.filter { it.isNotEmpty() }

fun joined(l: List<String>) = l.fold("") { acc, s -> acc + s }

fun lengthOrZero(s: String?) = s?.let { it.length } ?: 0

fun digits(n: Int) = buildString { repeat(n) { append(it) } }

fun grouped(m: MutableMap<String, MutableList<Int>>, k: String, v: Int) {
    m.getOrPut(k) { mutableListOf() }.add(v)
}

fun byLength(l: List<String>) = l.sortedBy { it.length }

fun longest(l: List<String>) = l.maxByOrNull { it.length }

fun indexed(l: List<String>) = l.mapIndexedNotNull { i, s -> if (i % 2 == 0) s.uppercase() else null }

fun pairs(m: Map<String, Int>) = m.entries.associate { (k, v) -> v to k }

fun firstLong(l: List<String>) = l.firstOrNull { it.length > 3 }

fun locked(lock: ReentrantLock, l: MutableList<String>) = lock.withLock { l.add("locked"); l.size }

fun counts(l: List<String>) = l.groupingBy { it.first() }.eachCount()

fun flat(l: List<List<String>>) = l.flatMap { inner -> inner.map { it.reversed() } }

fun applied(sb: StringBuilder) = sb.apply { append('!') }.also { it.append('?') }.toString()

fun main() {
    val words = listOf("kc", "kotlin", "", "jvm", "inline")
    println(lengths(words))
    println(nonEmpty(words))
    println(joined(words))
    println(lengthOrZero("four") + lengthOrZero(null))
    println(digits(5))
    val m = mutableMapOf<String, MutableList<Int>>()
    grouped(m, "a", 1)
    grouped(m, "a", 2)
    grouped(m, "b", 3)
    println(m)
    println(byLength(words))
    println(longest(words))
    println(indexed(words))
    println(pairs(mapOf("x" to 1, "y" to 2)))
    println(firstLong(words))
    println(locked(ReentrantLock(), mutableListOf("a")))
    println(counts(words.filter { it.isNotEmpty() }))
    println(flat(listOf(listOf("ab", "cd"), listOf("ef"))))
    println(applied(StringBuilder("x")))
}

// The types of mapped collection properties on Java classes whose getter
// a covariant Java override narrows, as TestCovariantMappedProps reads
// them: each line ends with a comment naming the diagnostics it reports,
// if any, or "error". kotlinc 2.4.21 types ConcurrentHashMap.keys by
// keySet()'s KeySetView and ConcurrentSkipListMap.keys by NavigableSet,
// while HashMap.keys stays MutableSet.
@file:Suppress("UNUSED_VARIABLE")

import java.util.NavigableSet
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ConcurrentSkipListMap

class Counts : ConcurrentHashMap<String, Int>()

fun f(m: ConcurrentHashMap<String, Int>, s: ConcurrentSkipListMap<String, Int>, h: HashMap<String, Int>, c: Counts) {
    val k: ConcurrentHashMap.KeySetView<String, Int> = m.keys
    val ns: NavigableSet<String> = s.keys
    val d: NavigableSet<String> = s.keys.descendingSet()
    val ck: ConcurrentHashMap.KeySetView<String, Int> = c.keys
    val hk: MutableSet<String> = h.keys
    val bad: ConcurrentHashMap.KeySetView<String, Int> = h.keys // error
    val vs: MutableCollection<Int> = m.values
    val es: MutableSet<MutableMap.MutableEntry<String, Int>> = m.entries
    val n: Int = m.size
}

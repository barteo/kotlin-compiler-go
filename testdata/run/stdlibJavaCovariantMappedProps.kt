import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ConcurrentSkipListMap

class Counts : ConcurrentHashMap<String, Int>()

fun main() {
    val m = ConcurrentHashMap<String, Int>()
    m.put("a", 1)
    val k: ConcurrentHashMap.KeySetView<String, Int> = m.keys
    println(k)
    println(m.keys.getMap() === m)

    val s = ConcurrentSkipListMap<String, Int>()
    s.put("b", 2)
    s.put("a", 1)
    val ns: java.util.NavigableSet<String> = s.keys
    println(ns.first())
    println(s.keys.descendingSet())

    val hm = java.util.HashMap<String, Int>()
    hm.put("x", 1)
    val hk: MutableSet<String> = hm.keys
    println(hk)

    val c = Counts()
    c.put("z", 26)
    val ck: ConcurrentHashMap.KeySetView<String, Int> = c.keys
    println(ck)

    val vs: MutableCollection<Int> = m.values
    val es: MutableSet<MutableMap.MutableEntry<String, Int>> = m.entries
    println(vs)
    println(es)
    println(m.size)
}

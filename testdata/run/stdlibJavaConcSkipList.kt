import java.util.NavigableSet
import java.util.TreeMap
import java.util.concurrent.ConcurrentNavigableMap
import java.util.concurrent.ConcurrentSkipListMap

fun attempt(what: String, f: () -> Any?) {
    try {
        println("$what: ${f()}")
    } catch (e: Exception) {
        println("$what: ${e.javaClass.name}")
    }
}

fun main() {
    val m = ConcurrentSkipListMap<String, Int>()
    for ((i, k) in listOf("d", "b", "a", "e", "c").withIndex()) m.put(k, i)
    println(m)
    println("${m.firstKey()} ${m.lastKey()} ${m.size}")
    println("${m.ceilingKey("bb")} ${m.floorEntry("bb")} ${m.higherKey("e")} ${m.lowerEntry("a")}")
    println("${m.firstEntry()} ${m.lastEntry()}")
    attempt("setValue") { m.firstEntry().setValue(9) }
    @Suppress("UNCHECKED_CAST")
    val mn = (m as Any) as ConcurrentSkipListMap<String?, Int?>
    attempt("put null key") { mn.put(null, 1) }
    attempt("put null value") { mn.put("z", null) }
    attempt("get null") { mn.get(null) }
    attempt("containsValue null") { mn.containsValue(null) }
    attempt("ceilingKey null") { mn.ceilingKey(null) }
    attempt("headMap null") { mn.headMap(null) }
    println("${m.containsKey("c")} ${m.containsValue(4)} ${m.get("zz")} ${m.getOrDefault("zz", -1)}")

    val desc: ConcurrentNavigableMap<String, Int> = m.descendingMap()
    println("$desc ${desc.firstKey()} ${desc.javaClass.name}")
    val sub: ConcurrentNavigableMap<String, Int> = m.subMap("b", "d")
    println("$sub ${m.headMap("c")} ${m.tailMap("c", false)} ${m.subMap("a", false, "e", true)}")
    attempt("sub put out of range") { sub.put("x", 1) }
    sub.put("bz", 7)
    println("$m ${sub.size}")
    sub.remove("bz")

    val ks: NavigableSet<String> = m.keys
    println("$ks ${ks.javaClass.name} ${ks.first()} ${ks.descendingSet()} ${m.descendingKeySet()} ${m.navigableKeySet().headSet("c")}")
    attempt("keySet add") { ks.add("q") }
    ks.remove("e")
    println("$m ${m.values} ${m.entries}")

    // Weakly consistent iterators: no ConcurrentModificationException.
    for (k in m.keys) {
        if (k == "b") m.put("bb", 10)
        if (k == "c") m.remove("d")
        print("$k ")
    }
    println(m)
    val it = m.entries.iterator()
    while (it.hasNext()) if (it.next().key == "bb") it.remove()
    println(m)

    println("${m.putIfAbsent("a", 5)} ${m.putIfAbsent("f", 5)} ${m.replace("f", 6)} ${m.replace("f", 1, 2)} ${m.remove("f", 6)} ${mn.remove("f", null)}")
    println("${m.compute("a") { _, v -> v!! + 100 }} ${m.computeIfAbsent("g") { 7 }} ${m.computeIfPresent("g") { _, _ -> null }} ${m.merge("a", 1, Int::plus)}")
    println(m)
    println("${m.pollFirstEntry()} ${m.pollLastEntry()} $m")

    val r = ConcurrentSkipListMap<String, Int>(reverseOrder())
    r.putAll(mapOf("x" to 1, "y" to 2, "w" to 3))
    println("$r ${r.comparator() != null}")
    val copy = ConcurrentSkipListMap(r)
    copy.put("v", 4)
    println("$copy ${ConcurrentSkipListMap(TreeMap(mapOf("q" to 1, "p" to 2)))}")
    attempt("map ctor with null") { ConcurrentSkipListMap(hashMapOf("a" to null)) }
    val cl = r.clone()
    cl.put("z", 0)
    println("$r $cl ${r == hashMapOf("x" to 1, "y" to 2, "w" to 3)} ${r.hashCode() == hashMapOf("x" to 1, "y" to 2, "w" to 3).hashCode()}")
    var sum = 0
    r.forEach { _, v -> sum += v }
    r.replaceAll { k, v -> v * 10 }
    println("$sum $r")

    val shared = ConcurrentSkipListMap<Int, Int>()
    val threads = (0 until 4).map { n -> Thread { for (i in 0 until 500) shared.merge(i % 50, 1, Int::plus) } }
    threads.forEach { it.start() }
    threads.forEach { it.join() }
    println("${shared.size} ${shared.values.sum()} ${shared[0]}")
}

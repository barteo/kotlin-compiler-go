import java.util.TreeSet
import java.util.ArrayList
import java.util.concurrent.*
import java.util.concurrent.atomic.LongAdder

fun main() {
    val d = LinkedBlockingDeque<Int>(3)
    println(d.offerFirst(1)); println(d.offerLast(2)); d.putFirst(0)
    println(d); println(d.remainingCapacity())
    println(d.offer(9)); println(d.offer(9, 10, TimeUnit.MILLISECONDS))
    try { d.addLast(5) } catch (e: IllegalStateException) { println(e.message) }
    try { d.push(5) } catch (e: IllegalStateException) { println(e.message) }
    println(d.peekFirst().toString() + " " + d.peekLast())
    println(d.takeLast()); println(d.takeFirst()); val pl: Int? = d.pollLast(1, TimeUnit.MILLISECONDS); println(pl); val pf: Int? = d.pollFirst(1, TimeUnit.MILLISECONDS); println(pf)
    val it = d.descendingIterator()
    d.addAll(listOf(4, 5, 6).let { ArrayList(it) })
    val ds = StringBuilder(); val di = d.descendingIterator(); while (di.hasNext()) ds.append(di.next()).append(','); println(ds)
    println(it.hasNext())
    val sink = ArrayList<Int>(); println(d.drainTo(sink, 2)); println(sink); println(d)
    val bd: BlockingDeque<String> = LinkedBlockingDeque()
    val th = Thread { Thread.sleep(20); bd.putLast("late") }
    th.start(); println(bd.takeFirst()); th.join()
    println(bd.remainingCapacity())
    try { bd.offer(null) } catch (e: NullPointerException) { println("npe") }

    val s = CopyOnWriteArraySet<String>()
    println(s.add("b")); println(s.add("a")); println(s.add("b"))
    println(s); println(s.addAll(java.util.Arrays.asList("c", "a", "d"))); println(s)
    println(s.contains("c")); println(s.remove("c")); println(s.size)
    for (x in s) s.add(x + x)
    println(s)
    println(s == TreeSet(s)); println(s.equals(ArrayList(s))); println(s.hashCode() == TreeSet(s).hashCode())
    println(CopyOnWriteArraySet(java.util.Arrays.asList(3, 1, 3, 2)))
    s.removeIf { it.length > 1 }; println(s)

    val m = ConcurrentHashMap<String, Int>()
    m["x"] = 1; m["y"] = 2
    val ks: ConcurrentHashMap.KeySetView<String, Int> = m.keySet(7)
    val plain = m.keys
    println(ks.javaClass.name); println(ks.map); println(ks.mappedValue); println(TreeSet(plain))
    try { (plain as MutableSet<String>).add("z") } catch (e: UnsupportedOperationException) { println("uoe") }
    println(ks.add("w")); println(m["w"]); ks.remove("w")
    val ks2 = m.keySet(0)
    println(ks2.add("z")); println(ks2.add("x")); println(TreeSet(m.entries.map { it.toString() }))
    println(TreeSet(ks)); println(ks.contains("z")); ks.remove("z"); println(m.size)
    val ns = ConcurrentHashMap.newKeySet<String>()
    println(ns.add("q")); println(ns.add("q")); println(ns.size); println(ns.map)
    println(ConcurrentHashMap.newKeySet<Int>(4).isEmpty())
    val acc = TreeSet<String>()
    m.forEach(1, { k, v -> "$k=$v" }) { acc.add(it) }
    m.forEachKey(1, { k -> k.uppercase() }) { acc.add(it) }
    m.forEachValue(1, { v -> v * 10 }) { acc.add(it.toString()) }
    m.forEachEntry(1, { e -> e.key + e.value }) { acc.add(it) }
    println(acc)
    println(m.searchEntries(1) { e -> if (e.value == 2) e.key else null })
    println(m.reduceEntries(1, { e -> e.value }, { a, b -> a + b }))
    val big = m.reduceEntries(1) { a, b -> if (a.value >= b.value) a else b }
    println(big.key + " " + big.value)

    val la = LongAdder()
    la.increment(); la.add(41); la.decrement(); la.increment()
    println(la); println(la.sum()); println(la.toInt()); println(la.toDouble())
    val ts = (1..4).map { Thread { repeat(1000) { la.increment() } } }
    ts.forEach { it.start() }; ts.forEach { it.join() }
    println(la.sumThenReset()); println(la.sum())
}

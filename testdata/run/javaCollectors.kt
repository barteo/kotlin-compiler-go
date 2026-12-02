import java.util.*
import java.util.function.*
import java.util.stream.*

fun show(vararg xs: Any?) {
    val sb = StringBuilder("[")
    var first = true
    for (x in xs) {
        if (!first) sb.append(", ")
        sb.append(x)
        first = false
    }
    println(sb.append("]"))
}

fun attempt(name: String, f: () -> Any?) {
    try {
        show(name, f())
    } catch (e: Exception) {
        show(name, "threw", e.toString())
    }
}

class City(val name: String, val country: String, val people: Int) {
    override fun toString() = name
}

fun cities(): Stream<City> = Stream.of(
    City("Paris", "FR", 2100), City("Lyon", "FR", 520), City("Berlin", "DE", 3700),
    City("Hamburg", "DE", 1900), City("Munich", "DE", 1500), City("Rome", "IT", 2800))

fun words(): Stream<String> = Stream.of("apple", "bob", "cat", "apple", "dog", "egg", "bob")

// Sorted copies, so that hash orders don't show.
fun <K, V> sortedMap(m: Map<K, V>): TreeMap<K, V> = TreeMap(m)

fun <T> sortedSet(s: Set<T>): TreeSet<T> = TreeSet(s)

fun main() {
    // Into collections.
    show(words().collect(Collectors.toList()))
    show(sortedSet(words().collect(Collectors.toSet())))
    show(words().collect(Collectors.toCollection { TreeSet<String>() }))
    show(words().collect(Collectors.toCollection { ArrayDeque<String>() }).peekLast())
    val ul = words().collect(Collectors.toUnmodifiableList())
    show(ul.size)
    attempt("unmodifiable add") { ul.add("x") }
    attempt("toUnmodifiableList null") { Stream.of("a", null).collect(Collectors.toUnmodifiableList()) }
    show(sortedSet(words().collect(Collectors.toUnmodifiableSet())))

    // toMap.
    show(sortedMap(cities().collect(Collectors.toMap({ it.name }, { it.people }))))
    attempt("duplicate key") { cities().collect(Collectors.toMap({ it.country }, { it.name })) }
    show(sortedMap(cities().collect(Collectors.toMap({ it.country }, { it.people }, { a, b -> a + b }))))
    show(cities().collect(Collectors.toMap({ it.country }, { it.name }, { a, b -> "$a+$b" }, { TreeMap<String, String>() })))
    show(cities().collect(Collectors.toMap({ it.name }, { it.country }, { a, _ -> a }, { LinkedHashMap<String, String>() })))
    attempt("toMap null value") { Stream.of("a").collect(Collectors.toMap({ it }, { null })) }
    show(sortedMap(words().distinct().collect(Collectors.toUnmodifiableMap({ it }, { it.length }))))
    show(sortedMap(words().collect(Collectors.toConcurrentMap({ it }, { 1 }, { a, b -> a + b }))))

    // joining.
    show(words().collect(Collectors.joining()), words().collect(Collectors.joining(", ")), words().limit(3).collect(Collectors.joining("-", "<", ">")))
    show(Stream.empty<String>().collect(Collectors.joining(",", "{", "}")))

    // groupingBy.
    show(sortedMap(cities().collect(Collectors.groupingBy { it.country })))
    show(cities().collect(Collectors.groupingBy({ it.country }, { TreeMap<String, Long>() }, Collectors.counting())))
    show(sortedMap(cities().collect(Collectors.groupingBy({ it.country }, Collectors.summingInt { it.people }))))
    show(sortedMap(cities().collect(Collectors.groupingBy({ it.country }, Collectors.mapping({ it.name }, Collectors.joining("/"))))))
    show(sortedMap(cities().collect(Collectors.groupingBy({ it.people > 2000 }, Collectors.averagingInt { it.people }))))
    show(sortedMap(words().collect(Collectors.groupingBy({ it.length }, Collectors.toCollection { TreeSet<String>() }))))
    val nested = cities().collect(Collectors.groupingBy({ it.country }, { TreeMap<String, TreeMap<String, List<City>>>() },
        Collectors.groupingBy({ if (it.people > 1800) "big" else "small" }, { TreeMap<String, List<City>>() }, Collectors.toList())))
    show(nested)
    show(sortedMap(cities().collect(Collectors.groupingByConcurrent({ it.country }, Collectors.counting()))))
    attempt("null key") { Stream.of("a").collect(Collectors.groupingBy { null }) }

    // partitioningBy.
    show(cities().collect(Collectors.partitioningBy { it.people > 2000 }))
    show(cities().collect(Collectors.partitioningBy({ it.country == "DE" }, Collectors.counting())))
    show(Stream.empty<City>().collect(Collectors.partitioningBy { it.people > 0 }))
    val part = Stream.of(1, 2, 3).collect(Collectors.partitioningBy { it > 1 })
    show(part.get(true), part.get(false), part.containsKey(true))

    // Counting, summing, averaging, summarizing.
    show(words().collect(Collectors.counting()), Stream.empty<String>().collect(Collectors.counting()))
    show(cities().collect(Collectors.summingInt { it.people }), cities().collect(Collectors.summingLong { it.people * 1000000L }), cities().collect(Collectors.summingDouble { it.people / 1000.0 }))
    show(cities().collect(Collectors.averagingInt { it.people }), cities().collect(Collectors.averagingLong { it.people.toLong() }), Stream.empty<City>().collect(Collectors.averagingDouble { 1.0 }))
    show(Stream.of(0.1, 0.2, 0.3).collect(Collectors.summingDouble { it }), Stream.of(0.1, 0.2, 0.3).collect(Collectors.averagingDouble { it }))
    show(cities().collect(Collectors.summarizingInt { it.people }))
    show(cities().collect(Collectors.summarizingLong { it.people.toLong() }))
    show(cities().collect(Collectors.summarizingDouble { it.people / 100.0 }))
    val st = cities().collect(Collectors.summarizingInt { it.people })
    show(st.count, st.sum, st.min, st.max, st.average)
    val is2 = IntSummaryStatistics()
    is2.accept(5); is2.accept(-5)
    st.combine(is2)
    show(st)
    show(LongSummaryStatistics(3, 1, 9, 12), IntSummaryStatistics())
    attempt("bad stats") { IntSummaryStatistics(2, 5, 1, 6) }

    // minBy, maxBy, reducing.
    val byPeople = Comparator.comparingInt<City> { it.people }
    show(cities().collect(Collectors.minBy(byPeople)), cities().collect(Collectors.maxBy(byPeople)), Stream.empty<City>().collect(Collectors.maxBy(byPeople)))
    show(Stream.of("bb", "aa", "c").collect(Collectors.maxBy(Comparator.comparingInt<String> { it.length })), Stream.of("bb", "aa", "c").collect(Collectors.minBy(Comparator.comparingInt<String> { 0 })))
    show(Stream.of(1, 2, 3, 4).collect(Collectors.reducing { a, b -> a * b }), Stream.of(1, 2, 3).collect(Collectors.reducing(10) { a, b -> a + b }))
    show(cities().collect(Collectors.reducing(0, { it.people }, { a, b -> Math.max(a, b) })))

    // Adapters.
    show(cities().collect(Collectors.filtering({ it.country != "DE" }, Collectors.mapping({ it.name }, Collectors.toList()))))
    show(sortedMap(cities().collect(Collectors.groupingBy({ it.country }, Collectors.filtering({ it.people > 2000 }, Collectors.counting())))))
    show(Stream.of("ab", "cd").collect(Collectors.flatMapping({ s -> s.chars().mapToObj { it.toChar() } }, Collectors.toList())))
    show(words().collect(Collectors.collectingAndThen(Collectors.toList()) { it.size }))
    show(words().collect(Collectors.collectingAndThen(Collectors.joining(",")) { "<$it>" }))
    show(cities().collect(Collectors.teeing(Collectors.counting(), Collectors.summingInt { it.people }) { n, s -> "$n cities, $s people" }))
    show(Stream.of(3, 1, 2).collect(Collectors.teeing(Collectors.minBy(Comparator.naturalOrder<Int>()), Collectors.maxBy(Comparator.naturalOrder<Int>())) { a, b -> a.get() * 10 + b.get() }))

    // A Collector's functions, called directly.
    @Suppress("UNCHECKED_CAST")
    val c = Collectors.toList<String>() as Collector<String, Any, List<String>>
    val acc = c.supplier().get()
    c.accumulator().accept(acc, "x")
    c.accumulator().accept(acc, "y")
    show(c.finisher().apply(acc), c.characteristics().contains(Collector.Characteristics.IDENTITY_FINISH))
    @Suppress("UNCHECKED_CAST")
    val j = Collectors.joining("+") as Collector<String, Any, String>
    val ja = j.supplier().get()
    j.accumulator().accept(ja, "p")
    j.accumulator().accept(ja, "q")
    show(j.finisher().apply(ja), j.characteristics().isEmpty())
    show(Collectors.toSet<String>().characteristics().contains(Collector.Characteristics.UNORDERED))

    // A program's own Collector as a downstream.
    val longest = Collector.of(
        { arrayOfNulls<String>(1) },
        { a: Array<String?>, s: String -> if (a[0] == null || s.length > a[0]!!.length) a[0] = s },
        { a: Array<String?>, b: Array<String?> -> a },
        { a: Array<String?> -> a[0] ?: "" })
    show(sortedMap(cities().collect(Collectors.groupingBy({ it.country }, Collectors.mapping({ it.name }, longest)))))
    show(Collector.of({ ArrayList<Int>() }, { l: ArrayList<Int>, x: Int -> l.add(x) }, { a: ArrayList<Int>, b: ArrayList<Int> -> a.addAll(b); a }).characteristics())
}

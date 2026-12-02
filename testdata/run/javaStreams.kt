import java.io.BufferedReader
import java.io.StringReader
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

fun ints(vararg xs: Int): ArrayList<Int> {
    val l = ArrayList<Int>()
    for (x in xs) l.add(x)
    return l
}

fun strs(vararg xs: String): ArrayList<String> {
    val l = ArrayList<String>()
    for (x in xs) l.add(x)
    return l
}

fun attempt(name: String, f: () -> Any?) {
    try {
        show(name, f())
    } catch (e: Exception) {
        show(name, "threw", e.toString())
    }
}

// String.lines, not the standard library's.
@Suppress("PLATFORM_CLASS_MAPPED_TO_KOTLIN")
fun jlines(s: String): Stream<String> = (s as java.lang.String).lines()

class Word(val text: String, val n: Int) {
    override fun toString() = text + n
}

// A spliterator of its own: the squares of 1..n.
class Squares(val n: Int) : Spliterator<Int> {
    var i = 1
    override fun tryAdvance(action: Consumer<in Int>): Boolean {
        if (i > n) return false
        action.accept(i * i)
        i++
        return true
    }
    override fun trySplit(): Spliterator<Int>? = null
    override fun estimateSize(): Long = (n - i + 1).toLong()
    override fun characteristics(): Int = Spliterator.ORDERED or Spliterator.SIZED
}

class Countdown(var n: Int) : Spliterators.AbstractIntSpliterator(java.lang.Long.MAX_VALUE, Spliterator.ORDERED) {
    override fun tryAdvance(action: IntConsumer): Boolean {
        if (n <= 0) return false
        action.accept(n--)
        return true
    }
}

fun main() {
    val nums = ints(5, 3, 8, 1, 9, 2, 7)

    // Laziness: each element goes through the whole pipeline before the next.
    val trace = StringBuilder()
    val r = nums.stream()
        .peek { trace.append("p").append(it).append(' ') }
        .filter { it > 2 }
        .map { trace.append("m").append(it).append(' '); it * 10 }
        .limit(3)
        .collect(Collectors.toList())
    show(r, trace)

    // Short circuits on infinite streams.
    show(Stream.iterate(1) { it * 2 }.limit(10).collect(Collectors.toList()))
    show(Stream.iterate(1, { it < 100 }, { it * 3 }).collect(Collectors.toList()))
    var g = 0
    show(Stream.generate { g++ }.skip(3).limit(4).collect(Collectors.toList()))
    show(IntStream.iterate(0) { it + 5 }.anyMatch { it > 40 }, IntStream.iterate(0) { it + 5 }.filter { it % 7 == 6 }.findFirst())

    // Matching, finding, counting.
    show(nums.stream().allMatch { it > 0 }, nums.stream().noneMatch { it > 8 }, nums.stream().anyMatch { it == 4 })
    show(nums.stream().count(), nums.stream().filter { it % 2 == 0 }.count(), Stream.empty<String>().findAny())
    show(nums.stream().findFirst(), nums.stream().min(Comparator.naturalOrder()), nums.stream().max(Comparator.naturalOrder()))
    attempt("findFirst null") { Stream.of(null, "a").findFirst() }

    // reduce, collect, toArray, toList.
    show(nums.stream().reduce(0) { a, b -> a + b }, nums.stream().reduce { a, b -> a * b }, Stream.empty<Int>().reduce { a, b -> a + b })
    show(strs("a", "bb", "ccc").stream().reduce(0, { acc, s -> acc + s.length }, { a, b -> a + b }))
    show(strs("x", "y").stream().collect({ StringBuilder() }, { sb, s -> sb.append(s).append('!') }, { a, b -> a.append(b) }))
    show(Arrays.toString(nums.stream().sorted().toArray()))
    val arr: Array<String> = strs("q", "r").stream().toArray { n -> arrayOfNulls<String>(n) }
    show(arr.size, arr[0], arr[1])
    val tl = Stream.of("a", null, "c").toList()
    show(tl, tl.size)
    attempt("toList add") { tl.add("d") }

    // sorted is stable; distinct keeps the first.
    val words = ArrayList<Word>()
    words.add(Word("b", 1)); words.add(Word("a", 2)); words.add(Word("b", 3)); words.add(Word("a", 4)); words.add(Word("c", 5))
    show(words.stream().sorted(Comparator.comparing<Word, String> { it.text }).collect(Collectors.toList()))
    show(words.stream().sorted(Comparator.comparing<Word, String> { it.text }.reversed()).collect(Collectors.toList()))
    show(Stream.of(3, 1, 3, 2, 1).distinct().collect(Collectors.toList()), IntStream.of(4, 4, 2, 4, 2).distinct().boxed().collect(Collectors.toList()))
    show(DoubleStream.of(0.0, -0.0, java.lang.Double.NaN, java.lang.Double.NaN).distinct().count())

    // skip, takeWhile, dropWhile.
    show(nums.stream().skip(4).collect(Collectors.toList()), nums.stream().skip(10).count())
    show(nums.stream().takeWhile { it != 1 }.collect(Collectors.toList()), nums.stream().dropWhile { it != 1 }.collect(Collectors.toList()))
    attempt("limit -1") { nums.stream().limit(-1) }

    // flatMap, mapMulti.
    show(Stream.of("ab", "cde").flatMap { s -> s.chars().mapToObj { c -> c.toChar() } }.collect(Collectors.toList()))
    show(Stream.of(1, 2, 3).flatMapToInt { IntStream.range(0, it) }.boxed().collect(Collectors.toList()))
    show(Stream.of(1, 2, 3).mapMulti<Int> { x, sink -> if (x != 2) { sink.accept(x); sink.accept(-x) } }.collect(Collectors.toList()))
    val closed = StringBuilder()
    show(Stream.of(1, 2).flatMap { x -> Stream.of(x, x).onClose { closed.append("c").append(x) } }.collect(Collectors.toList()), closed)

    // Reuse and close.
    val once = Stream.of(1, 2, 3)
    once.count()
    attempt("reuse") { once.count() }
    val s2 = Stream.of(1)
    s2.map { it }
    attempt("reuse parent") { s2.map { it } }
    val order = StringBuilder()
    val cs = Stream.of(1).onClose { order.append("1") }.onClose { order.append("2") }
    cs.close()
    cs.close()
    show(order)
    try {
        Stream.of(1).onClose { throw IllegalStateException("first") }.onClose { throw IllegalArgumentException("second") }.close()
    } catch (e: IllegalStateException) {
        show(e.message, e.suppressed.size, e.suppressed[0].message)
    }
    val cc = StringBuilder()
    val cat = Stream.concat(Stream.of(1, 2).onClose { cc.append("a") }, Stream.of(3).onClose { cc.append("b") })
    show(cat.collect(Collectors.toList()))
    cat.close()
    show(cc)
    show(Stream.of(1).parallel().isParallel, Stream.of(1).parallel().sequential().isParallel, nums.parallelStream().map { it + 1 }.collect(Collectors.toList()))

    // Iterators and builders.
    val it = Stream.of("x", "y").iterator()
    while (it.hasNext()) show(it.next())
    val pit = IntStream.rangeClosed(1, 3).iterator()
    var sum = 0
    while (pit.hasNext()) sum += pit.nextInt()
    show(sum)
    val b = Stream.builder<String>()
    b.accept("one")
    b.add("two").add("three")
    val built = b.build()
    show(built.collect(Collectors.toList()))
    attempt("builder after build") { b.add("four") }
    val ib = IntStream.builder()
    ib.add(4).add(5)
    show(ib.build().sum())

    // Primitive streams.
    show(IntStream.range(0, 5).sum(), IntStream.rangeClosed(1, 5).reduce(1) { a, c -> a * c }, IntStream.range(5, 5).count())
    show(IntStream.of(3, 1, 2).average(), IntStream.empty().average(), LongStream.of(1, 2).average(), IntStream.empty().max())
    show(IntStream.of(4, 2, 9).summaryStatistics())
    show(LongStream.rangeClosed(1, 4).summaryStatistics())
    show(DoubleStream.of(1.5, 2.25, -0.5).summaryStatistics())
    show(DoubleStream.empty().summaryStatistics())
    show(DoubleStream.of(0.1, 0.2, 0.3).sum(), DoubleStream.of(1e100, 1.0, -1e100).sum(), DoubleStream.of(0.1, 0.2, 0.3).average())
    show(IntStream.of(1, 2, 3).mapToLong { it * 10000000000L }.sum(), IntStream.of(1, 2).asDoubleStream().map { it / 4 }.boxed().collect(Collectors.toList()))
    show(IntStream.of(65, 66).mapToObj { Character.toString(it) }.collect(Collectors.joining()), LongStream.of(7, 8).mapToInt { it.toInt() * 2 }.max())
    show(Arrays.toString(IntStream.of(3, 1, 2).sorted().toArray()), Arrays.toString(DoubleStream.of(2.0, 1.0).map { it * it }.toArray()))
    show(DoubleStream.of(-0.0, 0.0).min(), DoubleStream.of(-0.0, 0.0).max(), DoubleStream.of(1.0, java.lang.Double.NaN).max())
    show(IntStream.of(1, 2, 3, 4).filter { it % 2 == 0 }.mapToObj { "n$it" }.collect(Collectors.toList()))
    val op = OptionalInt.of(5)
    show(op, op.asInt, op.isPresent, OptionalInt.empty(), OptionalInt.empty().orElse(-1), OptionalLong.of(9L), OptionalDouble.of(2.5))
    show(op == OptionalInt.of(5), op.hashCode(), OptionalDouble.empty().isEmpty, OptionalLong.empty().orElseGet { 3L })
    attempt("empty getAsInt") { OptionalInt.empty().asInt }

    // Sources.
    show(Arrays.stream(intArrayOf(1, 2, 3, 4), 1, 3).sum(), Arrays.stream(arrayOf("a", "b")).count(), Arrays.stream(doubleArrayOf(1.0, 2.0)).sum())
    attempt("Arrays.stream bad range") { Arrays.stream(intArrayOf(1, 2), 1, 5) }
    show("héllo".chars().count(), "a😀b".codePoints().count(), StringBuilder("xyz").chars().map { it - 'x'.code }.sum())
    show(jlines("one\ntwo\r\nthree\rfour\n").collect(Collectors.toList()), jlines("").count(), jlines("x\n\ny").count())
    show(BufferedReader(StringReader("l1\nl2\n")).lines().collect(Collectors.toList()))
    val bits = BitSet()
    bits.set(3); bits.set(10); bits.set(64)
    show(bits.stream().boxed().collect(Collectors.toList()))
    show(Optional.of("v").stream().count(), Optional.empty<String>().stream().count())
    val tree = TreeSet<String>()
    tree.add("pear"); tree.add("apple"); tree.add("fig")
    show(tree.stream().map { it.length }.collect(Collectors.toList()))
    val map = TreeMap<String, Int>()
    map.put("b", 2); map.put("a", 1)
    show(map.navigableKeySet().stream().map { it + "=" + map.get(it) }.collect(Collectors.toList()))
    show(Arrays.asList(3, 4).stream().mapToInt { it }.sum(), ArrayDeque(nums).stream().skip(5).collect(Collectors.toList()))

    // Late binding: the list is read when the terminal operation runs.
    val late = ints(1, 2)
    val ls = late.stream()
    late.add(3)
    show(ls.collect(Collectors.toList()))

    // Spliterators and StreamSupport.
    show(StreamSupport.stream(Squares(4), false).collect(Collectors.toList()))
    show(StreamSupport.stream(Squares(5), false).count())
    show(StreamSupport.intStream(Countdown(4), false).boxed().collect(Collectors.toList()))
    val sit = Spliterators.spliteratorUnknownSize(strs("i", "j").iterator(), Spliterator.ORDERED)
    show(sit.estimateSize() == java.lang.Long.MAX_VALUE, sit.hasCharacteristics(Spliterator.ORDERED), sit.exactSizeIfKnown)
    show(StreamSupport.stream(sit, false).collect(Collectors.toList()))
    val asp = Arrays.spliterator(arrayOf("u", "v", "w"))
    show(asp.estimateSize(), asp.hasCharacteristics(Spliterator.SIZED))
    asp.tryAdvance { show("first", it) }
    show(asp.estimateSize())
    asp.forEachRemaining { show("rest", it) }
    val lsp = nums.spliterator()
    show(lsp.exactSizeIfKnown, lsp.hasCharacteristics(Spliterator.ORDERED))
    val ip = Spliterators.spliterator(intArrayOf(7, 8, 9), 0)
    ip.forEachRemaining(IntConsumer { show("int", it) })
    show(Spliterators.emptySpliterator<String>().tryAdvance { show("never") })
    val sIter = Spliterators.iterator(Squares(3))
    while (sIter.hasNext()) show("sq", sIter.next())
    show(StreamSupport.stream({ strs("late").spliterator() }, Spliterator.SIZED, false).collect(Collectors.toList()))

    // A user's Collector.
    val joiner = Collector.of(
        { StringJoiner("|", "<", ">") },
        { j: StringJoiner, s: String -> j.add(s) },
        { a: StringJoiner, c: StringJoiner -> a.merge(c) },
        { j: StringJoiner -> j.toString() })
    show(strs("p", "q", "r").stream().collect(joiner))
    val counter = Collector.of(
        { IntArray(1) },
        { a: IntArray, _: String -> a[0]++ },
        { a: IntArray, c: IntArray -> a[0] += c[0]; a },
        Collector.Characteristics.IDENTITY_FINISH)
    show(strs("a", "b").stream().collect(counter)[0])

    // Primitive functional interfaces' defaults.
    val even = IntPredicate { it % 2 == 0 }
    val big = IntPredicate { it > 5 }
    show(IntStream.range(0, 10).filter(even.and(big)).boxed().collect(Collectors.toList()), IntStream.range(0, 10).filter(even.negate().or(big)).count())
    val inc = IntUnaryOperator { it + 1 }
    val dbl = IntUnaryOperator { it * 2 }
    show(inc.andThen(dbl).applyAsInt(3), inc.compose(dbl).applyAsInt(3), IntUnaryOperator.identity().applyAsInt(7))
    val log = StringBuilder()
    IntConsumer { log.append("a").append(it) }.andThen { log.append("b").append(it) }.accept(1)
    show(log)
    val bp = BiPredicate<String, Int> { s, n -> s.length == n }
    show(bp.test("ab", 2), bp.negate().test("ab", 2), bp.and { _, n -> n > 5 }.test("ab", 2), bp.or { _, n -> n > 1 }.test("abc", 2))

    // Random's streams.
    show(Random(42).ints(5, 0, 10).boxed().collect(Collectors.toList()))
    show(Random(7).longs(3, 100, 200).boxed().collect(Collectors.toList()))
    show(Random(1).doubles(2).map { Math.floor(it * 1000) }.boxed().collect(Collectors.toList()))
    show(Random(3).ints(4).count())
    attempt("ints bad bound") { Random(1).ints(10, 5) }
}

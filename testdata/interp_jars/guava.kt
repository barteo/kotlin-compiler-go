// JARS: guava-33.4.6-jre.jar failureaccess-1.0.3.jar
import com.google.common.base.Joiner
import com.google.common.base.Preconditions
import com.google.common.base.Splitter
import com.google.common.base.Strings
import com.google.common.collect.ImmutableList
import com.google.common.collect.ImmutableMap
import com.google.common.collect.ImmutableSet
import com.google.common.collect.Lists
import com.google.common.collect.HashMultimap
import com.google.common.collect.Ordering

fun main() {
    val list = ImmutableList.of("pear", "apple", "fig")
    println(list)
    println(ImmutableList.copyOf(listOf(3, 1, 2)).reverse())
    val map = ImmutableMap.builder<String, Int>().put("a", 1).put("b", 2).put("c", 3).build()
    println(map)
    println(ImmutableSet.of(3, 1, 3, 2))
    println(Joiner.on(", ").skipNulls().join(listOf("x", null, "y")))
    println(Joiner.on('&').withKeyValueSeparator("=").join(map))
    println(Splitter.on(',').trimResults().omitEmptyStrings().splitToList(" a, b,, c "))
    println(Splitter.on('&').withKeyValueSeparator('=').split("k=v&x=y"))
    println(Strings.padStart("7", 3, '0') + " " + Strings.repeat("ab", 3) + " " + Strings.isNullOrEmpty(""))
    println(Lists.partition(listOf(1, 2, 3, 4, 5), 2))
    println(Ordering.natural<String>().sortedCopy(list))
    val mm = HashMultimap.create<String, Int>()
    mm.put("a", 1); mm.put("a", 2); mm.put("b", 3)
    println(mm.get("a").sorted().toString() + " " + mm.size())
    try {
        Preconditions.checkArgument(list.size > 5, "too few: %s", list.size)
    } catch (e: IllegalArgumentException) {
        println("IAE: " + e.message)
    }
    try {
        list.add("x")
    } catch (e: UnsupportedOperationException) {
        println("UOE")
    }
}

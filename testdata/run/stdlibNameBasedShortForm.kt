// kotlinc: -Xname-based-destructuring=complete
// The short form of name-based destructuring, an experimental feature of
// Kotlin 2.5: (a, b) reads the properties a and b, (x = a) renames.

data class Person(val name: String, val age: Int)

class Point(val x: Int, val y: Int) {
    val sum: Int get() = x + y
}

class Counter {
    var reads = 0
    val next: Int get() = ++reads
}

fun main() {
    val p = Person("Ann", 30)
    val (age, name) = p
    println("$name $age")

    val (years = age, who: String = name) = p
    println("$who $years")

    val (sum, y) = Point(3, 4)
    println("$sum $y")

    val c = Counter()
    val (first = next, second = next) = c
    println("$first $second ${c.reads}")

    val people = listOf(Person("Cy", 1), Person("Di", 2))
    for ((age, name) in people) print("$name=$age ")
    println()
    println(people.map { (n = name, age) -> "$n$age" })
    println(people.mapIndexed { i, (name) -> "$i$name" })

    for ((key, value) in mapOf("k" to 1)) println("$key->$value")
    for ((value, key) in mapOf("v" to 2)) println("$key->$value")

    // _ = p reads p and declares nothing, any number of times.
    val d = Counter()
    val (_ = next, n = next) = d
    val (_ = next) = d
    for ((_ = next) in listOf(d)) {}
    listOf(d).forEach { (_ = next, `_` = next) -> print("${`_`} ") }
    println("$n ${d.reads}")
}

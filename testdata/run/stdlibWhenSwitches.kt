// whens that kotlinc compiles to tableswitch and lookupswitch: on Int,
// Char and String subjects, and on enums through $WhenMappings arrays.

enum class Color { RED, GREEN, BLUE, BLACK }
enum class Size { S, M, L }

const val SEVEN = 7

fun dense(x: Int) = when (x) {
    1 -> "one"
    2, 3 -> "two or three"
    5 -> "five"
    SEVEN -> "seven"
    else -> "other"
}

fun sparse(x: Int) = when (x) {
    -1000 -> "minus"
    0 -> "zero"
    1000000 -> "million"
    Int.MAX_VALUE -> "max"
    Int.MIN_VALUE -> "min"
    else -> "other"
}

fun repeated(x: Int) = when (x) {
    1 -> "first"
    2, 1 -> "second"
    1, 2 -> "never"
    else -> "other"
}

fun noElse(x: Int): Int {
    var r = 0
    when (x) {
        1 -> r = 10
        2 -> r = 20
        3 -> r = 30
    }
    return r
}

fun chars(c: Char) = when (c) {
    'a', 'e', 'i', 'o', 'u' -> "vowel"
    ' ' -> "space"
    'é' -> "accent"
    else -> "consonant"
}

fun strings(s: String?) = when (s) {
    "Aa" -> "Aa"
    "BB" -> "BB" // the same hash code as "Aa"
    "apple" -> "fruit"
    "carrot", "pea" -> "vegetable"
    "" -> "empty"
    null -> "null"
    else -> "unknown"
}

fun stringsNoNull(s: String?) = when (s) {
    "x" -> 1
    "y" -> 2
    "z" -> 3
    else -> 0
}

fun subjectless(x: Int) = when {
    x == 1 -> "one"
    x == 2 -> "two"
    x == 3 -> "three"
    else -> "many"
}

fun colors(c: Color) = when (c) {
    Color.RED -> "warm"
    Color.GREEN, Color.BLUE -> "cool"
    else -> "dark"
}

fun nullableColor(c: Color?) = when (c) {
    Color.BLUE -> "blue"
    null -> "none"
    Color.RED -> "red"
    else -> "other"
}

fun exhaustive(s: Size): Int = when (s) {
    Size.S -> 1
    Size.M -> 2
    Size.L -> 3
}

fun nested(c: Color, s: Size) = when (c) {
    Color.RED -> when (s) {
        Size.L -> "big red"
        else -> "red"
    }
    Color.BLACK -> "black"
    else -> when (s) {
        Size.S -> "small"
        Size.M, Size.L -> "not small"
    }
}

fun guarded(c: Color, flag: Boolean) = when (c) {
    Color.RED if flag -> "flagged red"
    Color.RED -> "red"
    Color.GREEN -> "green"
    else -> "other"
}

fun withIn(x: Int) = when (x) {
    1 -> "one"
    in 2..5 -> "few"
    6 -> "six"
    else -> "many"
}

class Box(val c: Color) {
    fun describe() = when (c) {
        Color.RED -> "box of red"
        Color.BLACK -> "box of black"
        else -> "box"
    }

    fun local(): String {
        class L {
            fun f(s: Size) = when (s) {
                Size.M -> "local M"
                else -> "local"
            }
        }
        val o = object {
            fun g(s: Size) = when (s) {
                Size.L -> "object L"
                else -> "object"
            }
        }
        return L().f(Size.M) + " " + o.g(Size.L)
    }

    companion object {
        fun of(s: Size) = when (s) {
            Size.S -> Box(Color.RED)
            else -> Box(Color.BLUE)
        }
    }
}

interface Sized {
    val size: Size
    fun label() = when (size) {
        Size.S -> "small"
        Size.M -> "medium"
        Size.L -> "large"
    }
}

object Medium : Sized {
    override val size = Size.M
}

val lambda = { c: Color ->
    when (c) {
        Color.GREEN -> "lambda green"
        else -> "lambda"
    }
}

fun main() {
    for (x in listOf(0, 1, 2, 3, 4, 5, 7, 8)) println("$x ${dense(x)}")
    for (x in listOf(-1000, 0, 1, 1000000, Int.MAX_VALUE, Int.MIN_VALUE)) println("$x ${sparse(x)}")
    for (x in 0..3) println("$x ${repeated(x)} ${noElse(x)} ${subjectless(x)} ${withIn(x)}")
    println(withIn(6))
    for (c in "ab é") println("$c ${chars(c)}")
    for (s in listOf("Aa", "BB", "C#", "apple", "carrot", "pea", "", null, "other")) println("$s ${strings(s)}")
    for (s in listOf("x", "y", "z", null, "w")) println("$s ${stringsNoNull(s)}")
    for (c in Color.entries) {
        println("$c ${colors(c)} ${nullableColor(c)} ${guarded(c, true)} ${guarded(c, false)}")
        for (s in Size.entries) println("$c $s ${nested(c, s)} ${exhaustive(s)}")
        println(Box(c).describe())
        println(lambda(c))
    }
    println(nullableColor(null))
    println(Box.of(Size.S).describe() + " " + Box.of(Size.L).describe())
    println(Box(Color.RED).local())
    println(Medium.label())
}

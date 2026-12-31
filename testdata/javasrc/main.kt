import app.Named
import app.Square
import text.StaticCalls
import util.Defaults
import util.Events
import util.Flags
import util.Registry
import widget.Panels

// The module's Java classes, which kc reads from their sources.
const val SIDES = Square.SIDES + 1

@Suppress(Square.KIND)
fun main() {
    val s = Square(2.0)
    println(s)
    println(s.label())
    println("${Square.SIDES} ${Square.CORNERS} ${Square.KIND} ${Square.BIG} ${Square.FIRST} ${Square.LAST} ${Square.HALF}")
    println(SIDES)
    when (4) {
        Square.SIDES -> println("four sides")
        else -> println("other")
    }
    if (Square.DEBUG) println("debug")
    println(Square.twice("a"))
    println(Square.sum(1, 2, 3))
    println(Square.describe(s))
    val b = Square.Builder().side(3.0).build()
    println(b.area())
    for (c in Square.Color.values()) println("${c.name} ${c.code()}")
    println(Square.Color.valueOf("GREEN").ordinal)
    println(s.accept(Square.Visitor { it.side * 10 }))
    val v = object : Square.Visitor<String> {
        override fun visit(s: Square) = "visited ${s.side}"
    }
    println(s.accept(v) + " by " + v.name())
    s.twin = b
    println(s.twin)
    println(s.side)
    val r = Registry<Square>()
    r.add(s)
    r.add(b)
    println(Registry.PREFIX)
    println(r.all().map { it.area() })
    println(r.first().label())
    val named: Named = s
    println(named.label())
    widgets()
    println(StaticCalls.all())
    println(Events().describe())
    val flags = Flags()
    flags.isEvent = true
    flags.isReady = false
    println("${flags.isEvent} ${flags.isReady}")
    println(Panels(text.Panel(listOf("a", "b"), "t")).build())
    println(Defaults.describe())
    println(util.LookupUser.count())
    // The parameter of a SAM constructor's lambda whose type the generic
    // Java method infers is a box, which an operator unboxes.
    val found = util.Finder.find(listOf(1, 2, 3, 4), java.util.function.Predicate { it > 2 })
    val none = util.Finder.find(listOf(1, 2), java.util.function.Predicate { it + 1 > 5 }, 9)
    println("$found $none")
    interop.interopDemo()
    interop.genericSupersDemo()
    exposed.exposedDemo()
    util.batchDemo()
    serial.serialDemo()
    util.marksDemo()
}

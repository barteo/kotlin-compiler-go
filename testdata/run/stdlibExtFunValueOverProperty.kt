// A receiver's property whose value can't be invoked with the arguments
// gives way to a value of extension function type in scope: x.p() is
// then p(x).

class Fits {
    val style: () -> String = { "property" }
}

class Unfit {
    val style: (Int) -> String = { "property $it" }
}

class Plain {
    val style: Int = 1
}

fun fits(style: Fits.() -> String) = Fits().style()

fun unfit(style: Unfit.() -> String) = Unfit().style()

fun unfitArg(style: Unfit.() -> String) = Unfit().style(2)

fun plain(style: Plain.() -> String) = Plain().style()

fun javaGetter(name: Thread.() -> String) = Thread("t").name()

fun kotlinLibrary(first: Pair<Int, Int>.() -> String) = (1 to 2).first()

fun main() {
    println(fits { "local" })
    println(unfit { "local" })
    println(unfitArg { "local" })
    println(plain { "local ${style + 1}" })
    println(javaGetter { "local $name" })
    println(kotlinLibrary { "local $first" })
}

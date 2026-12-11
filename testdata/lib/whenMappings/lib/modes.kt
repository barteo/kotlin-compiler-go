package modes

// Public inline functions whose whens on enums read the library's
// $WhenMappings arrays, from the code inlined into the program.

enum class Mode { READ, WRITE, APPEND, NONE }

inline fun describe(m: Mode?): String = when (m) {
    Mode.READ -> "r"
    Mode.WRITE, Mode.APPEND -> "w"
    null -> "-"
    else -> "?"
}

inline fun <T> pick(m: Mode, read: () -> T, other: () -> T): T = when (m) {
    Mode.READ -> read()
    else -> other()
}

class Opener(val mode: Mode) {
    inline fun open(name: String): String = when (mode) {
        Mode.APPEND -> "$name+"
        Mode.NONE -> name
        else -> "$name:" + describe(mode)
    }

    fun flags() = when (mode) {
        Mode.READ -> 1
        Mode.WRITE -> 2
        Mode.APPEND -> 6
        Mode.NONE -> 0
    }
}

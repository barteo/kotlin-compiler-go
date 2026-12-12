// A return that can't leave where it is, out of a local function, a local
// class's init block or an object's function to the function around it,
// is RETURN_NOT_ALLOWED, and its value is checked against that function's
// return type too, as in K2. One out of a class's init block has none.

fun f(): String {
    fun g() {
        return@f 1 // ERROR is not allowed here
    }
    return ""
}

class A {
    init {
        return 1 // ERROR is not allowed here
    }
}

fun k(): Int {
    class L {
        init { return@k "" } // ERROR is not allowed here
    }
    val o = object { fun m() { return@k 2 } } // ERROR is not allowed here
    return 0
}

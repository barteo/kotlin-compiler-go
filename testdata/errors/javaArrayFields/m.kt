// A Java field of an array type, T[], is Array<(out) T>! in Kotlin, as
// in K2: it takes arrays of T's subtypes, at each level of an array of
// arrays, but not arrays of other types.
fun test(j: J<CharSequence>, raw: J<*>) {
    j.chars = arrayOf<String>("a")
    j.chars = arrayOf<Int>(1) // ERROR type mismatch
    j.nested = arrayOf<Array<String>>()
    J.objects = arrayOf<String>("x")
    raw.chars = arrayOf<String>("r")
    raw.nested = arrayOf<Array<String>>() // ERROR type mismatch
    var local = j.chars
    local = arrayOf<String>("b")
    val strings: Array<String> = j.chars // ERROR type mismatch
}

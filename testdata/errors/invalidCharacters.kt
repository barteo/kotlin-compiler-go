// INVALID_CHARACTERS: a declaration's name in backticks with a character
// the JVM doesn't allow in one, .;[]/<>:\. As a class's name, / and ..
// would also have put its class file outside the output directory.

class `x/../../evil1` // ERROR name contains illegal characters: ./
class Outer {
    class `/../../evil2` // ERROR name contains illegal characters: ./
    fun `m/../x`() = { 1 } // ERROR name contains illegal characters: ./
    val `v;` = 1 // ERROR name contains illegal characters: ;
}
object `x/../evil3` // ERROR name contains illegal characters: ./
interface `x/../evil4` // ERROR name contains illegal characters: ./
class `..` // ERROR name contains illegal characters: .
class `a\b` // ERROR name contains illegal characters: \
class `A<B>` // ERROR name contains illegal characters: <>
class `a:b`<`T[]`> // ERROR name contains illegal characters: :
typealias `x/../evil5` = Int // ERROR name contains illegal characters: ./
enum class E { `x/../evil6` } // ERROR name contains illegal characters: ./

fun `x/../evil7`(`p.q`: Int) {} // ERROR name contains illegal characters: ./

fun locals(): Int {
    class `x/../evil8` // ERROR name contains illegal characters: ./
    fun `l/f`() {} // ERROR name contains illegal characters: /
    val `a.b` = 1 // ERROR name contains illegal characters: .
    val o = object { fun `a/../../evil9`() = { 1 } } // ERROR name contains illegal characters: ./
    return `a.b`
}

// Fine: a name in backticks with spaces, $ or dangerous characters only.
class `has space$`

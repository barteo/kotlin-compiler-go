package lexer

sealed class Json(val lenient: Boolean) {
    companion object Default : Json(false)
}

fun StringLexer(json: Json, source: String) = StringLexer(source, json.lenient)

open class StringLexer(val source: String, val lenient: Boolean)

class Date(val year: Int, val month: Int, val day: Int)

@Suppress("INVISIBLE_MEMBER", "INVISIBLE_REFERENCE") // ERROR_SUPPRESSION
@kotlin.internal.LowPriorityInOverloadResolution
fun Date(year: Int, monthNumber: Int, dayOfMonth: Int): Date = Date(year, monthNumber, dayOfMonth)

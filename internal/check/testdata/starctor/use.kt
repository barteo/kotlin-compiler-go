// The errors kotlinc 2.5.0 reports below, as TestStarImportedCtorAndFun reads them:
// none. A star import brings a class and a function of its name, and the call
// takes the one its arguments' types fit, as in kotlinx.serialization's JSON
// format: the function, for a companion object of type Json.
package use

import lexer.*

abstract class Primitive { abstract val content: String }

fun Primitive.lexer() = StringLexer(Json.Default, content).source
fun parse(text: String) = StringLexer(text, true).source

// The constructor wins over a @LowPriorityInOverloadResolution function, as
// kotlinx-datetime's LocalDate(year, month, day).
fun date(year: Int, month: Int, day: Int) = Date(year, month, day).day

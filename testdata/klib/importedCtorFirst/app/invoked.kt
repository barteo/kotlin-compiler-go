package invoked

import q.Style

val Style: (String) -> String = { "property $it" }

fun calls() = listOf(Style().toString(), Style(3).toString(), Style("x"))

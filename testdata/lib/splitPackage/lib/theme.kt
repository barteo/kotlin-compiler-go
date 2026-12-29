package app.theme

class Color(val name: String)

val light = Color("light")
var dark = Color("dark")
fun mix(a: Color, b: Color): Color = Color("${a.name}+${b.name}")

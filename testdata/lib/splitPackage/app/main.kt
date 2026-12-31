val shown = app.theme.light

fun main() {
    println(shown.name)
    app.theme.dark = app.theme.mix(app.theme.dark, app.theme.sepia)
    println(app.theme.dark.name)
    println(app.theme.invert(app.theme.light).name)
    println(listOf(app.theme.light, app.theme.sepia).map { it.name })
}

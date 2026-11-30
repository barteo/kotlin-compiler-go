import r.Lists
import r.Response
import r.wrap

fun main() {
    val names = listOf("a", "", "b")
    println(Lists.nonEmpty(Response.success(names)))
    println(Lists.nonEmpty(wrap(names)))
}

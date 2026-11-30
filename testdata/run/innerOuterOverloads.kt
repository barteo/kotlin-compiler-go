// An unqualified call in an inner class whose own functions of the name
// can't take the arguments' types is the outer class's, as each level of
// scope in Kotlin; one its own functions can take is its own.

class Config(val name: String)

class Spec {
    inner class IncludeExclude {
        inner class Rule {
            fun go(): String = check("rule", excludes = "a")

            fun own(): String = check("own", "c")

            private fun check(path: String, excludes: String? = null, includes: String? = null): String =
                if (path == "own") "inner $path $excludes $includes" else check(path, Config("$excludes"))
        }

        private fun check(path: String, config: Config): String = "outer $path ${config.name}"
    }
}

fun main() {
    val rule = Spec().IncludeExclude().Rule()
    println(rule.go())
    println(rule.own())
}

// A call of a class's name whose constructors can't take the arguments
// calls its companion's invoke operator, as kotlinc does, also where an
// argument is a call with callable references, which kc doesn't check
// ahead: listOf(::A, ::B) is a List, whatever its element type, so not
// the Map the constructor takes. detekt's RuleSet(id, listOf(::Rule)).

class Config(val name: String)

open class Rule(val config: Config)

class A(config: Config) : Rule(config)

class B(config: Config) : Rule(config)

class RuleSet(val id: String, val rules: Map<String, (Config) -> Rule>) {
    companion object {
        operator fun invoke(id: String, rules: List<(Config) -> Rule>): RuleSet =
            RuleSet(id, rules.associateBy { it(Config("c"))::class.simpleName ?: "?" })
    }
}

fun main() {
    println(RuleSet("refs", listOf(::A, ::B)).rules.keys)
    println(RuleSet("map", mapOf("a" to ::A)).rules.keys)
    println(RuleSet("list", listOf<(Config) -> Rule>(::B)).rules.keys)
}

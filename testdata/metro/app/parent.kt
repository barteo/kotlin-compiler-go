package app

import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.GraphExtension
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.Provider
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.createGraph

// A graph's @Provides functions whose dependencies only its extension
// provides, directly or through an injected class: the extension calls
// them with its own.

abstract class VisitScope private constructor()

class Visitor(val name: String)

class Greeting(val text: String)

@Inject
class Badge(private val visitor: Visitor, private val prefix: String) {
    val label get() = "$prefix-${visitor.name}"
}

@GraphExtension(VisitScope::class)
interface VisitGraph {
    val greeting: Greeting
    val greetings: Provider<Greeting>
    val badgeLabel: CharSequence

    @GraphExtension.Factory
    fun interface Factory {
        fun visit(@Provides visitor: Visitor): VisitGraph
    }
}

@DependencyGraph
interface HostGraph : VisitGraph.Factory {
    val prefix: String

    @Provides
    fun greeting(visitor: Visitor, prefix: String): Greeting = Greeting("$prefix ${visitor.name}")

    @Provides
    fun badgeLabel(badge: Badge): CharSequence = badge.label

    @Provides
    fun prefix(): String = "hello"
}

fun parentProvides() {
    val host = createGraph<HostGraph>()
    val visit = host.visit(Visitor("ada"))
    println("${visit.greeting.text} ${visit.greetings().text} ${visit.badgeLabel} ${host.prefix}")
}

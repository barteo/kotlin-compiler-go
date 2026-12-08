package app

import dev.zacsweers.metro.ContributesIntoSet
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.Origin
import dev.zacsweers.metro.createGraph

abstract class ToolScope private constructor()

interface Tool {
    val name: String
}

@ContributesIntoSet(ToolScope::class)
@Inject
class Hammer : Tool {
    override val name = "hammer"
}

// Generated from Hammer, it goes where Hammer goes.
@Origin(Hammer::class)
@ContributesIntoSet(ToolScope::class)
@Inject
class HammerHandle : Tool {
    override val name = "handle"
}

@ContributesIntoSet(ToolScope::class)
@Inject
class Saw : Tool {
    override val name = "saw"
}

@Origin(Saw::class)
@ContributesIntoSet(ToolScope::class)
@Inject
class SawBlade : Tool {
    override val name = "blade"
}

@ContributesIntoSet(ToolScope::class, replaces = [Saw::class])
@Inject
class Drill : Tool {
    override val name = "drill"
}

@DependencyGraph(ToolScope::class)
interface ToolGraph {
    val tools: Set<Tool>
}

@DependencyGraph(ToolScope::class, excludes = [Hammer::class])
interface NoHammerGraph {
    val tools: Set<Tool>
}

fun origins() {
    println(createGraph<ToolGraph>().tools.map { it.name }.sorted())
    println(createGraph<NoHammerGraph>().tools.map { it.name }.sorted())
}

package app

import dev.zacsweers.metro.ContributesIntoMap
import dev.zacsweers.metro.ContributesIntoSet
import dev.zacsweers.metro.ContributesTo
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.GraphExtension
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.Provider
import dev.zacsweers.metro.SingleIn
import dev.zacsweers.metro.StringKey
import dev.zacsweers.metro.createGraph

// One provider of a binding, which all requests share, as Metro's
// graphs: not a Lazy, nor a provider of one.

abstract class ProviderScope private constructor()

@Inject class Part

@SingleIn(ProviderScope::class) @Inject class OnePart

@Inject
class PartUser(
    val p1: Provider<Part>,
    val p2: Provider<Part>,
    val f1: () -> Part,
    val l1: Lazy<Part>,
    val l2: Lazy<Part>,
    val pl1: Provider<Lazy<Part>>,
    val pl2: Provider<Lazy<Part>>,
)

interface Shape

@Inject @ContributesIntoMap(ProviderScope::class) @StringKey("square") class Square : Shape

@Inject @ContributesIntoSet(ProviderScope::class) class Circle : Shape

@DependencyGraph(ProviderScope::class)
interface ProviderGraph {
    val part: Provider<Part>
    val partAgain: Provider<Part>
    val partFun: () -> Part
    val partLazy: Lazy<Part>
    val one: Provider<OnePart>
    val user: PartUser
    val shapes: Map<String, Provider<Shape>>
    val shapesProvider: Provider<Map<String, Provider<Shape>>>
    val shapeSet: Set<Shape>
    val shapeSetProvider: Provider<Set<Shape>>
    val child: ProviderChild.Factory
}

@GraphExtension
interface ProviderChild {
    val part: Provider<Part>
    val one: Provider<OnePart>

    @GraphExtension.Factory
    @ContributesTo(ProviderScope::class)
    fun interface Factory {
        fun create(): ProviderChild
    }
}

fun providers() {
    val g = createGraph<ProviderGraph>()
    val u = g.user
    println(listOf(g.part === g.part, g.part === g.partAgain, (g.partFun as Any) === g.part, g.one === g.one))
    println(listOf(u.p1 === u.p2, u.p1 === g.part, (u.f1 as Any) === g.part, u.p1 === g.user.p1))
    println(listOf(g.partLazy === g.partLazy, u.l1 === u.l2, u.pl1 === u.pl2))
    println(listOf(g.shapes === g.shapes, g.shapes["square"] === g.shapes["square"], g.shapesProvider() === g.shapes))
    println(listOf(g.shapeSet === g.shapeSet, g.shapeSetProvider === g.shapeSetProvider))
    val c = g.child.create()
    println(listOf(c.part === g.part, c.one === g.one, c.part === c.part))
}

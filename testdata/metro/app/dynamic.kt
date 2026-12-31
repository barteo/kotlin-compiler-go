package app

import dev.zacsweers.metro.BindingContainer
import dev.zacsweers.metro.Binds
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.createDynamicGraph
import dev.zacsweers.metro.createDynamicGraphFactory
import dev.zacsweers.metro.createGraph
import dev.zacsweers.metro.createGraphFactory

interface Clock {
    fun now(): String
}

@Inject
class RealClock : Clock {
    override fun now() = "real"
}

class FakeClock(private val at: String) : Clock {
    override fun now() = "fake $at"
}

@BindingContainer
interface RealClocks {
    @Binds val RealClock.bind: Clock
}

@BindingContainer
class FakeClocks(private val at: String) {
    @Provides fun clock(): Clock = FakeClock(at)
}

@BindingContainer
object Labels {
    @Provides fun label(): String = "fake"
}

@DependencyGraph(bindingContainers = [RealClocks::class])
interface ClockGraph {
    val clock: Clock

    @DependencyGraph.Factory
    fun interface Factory {
        fun create(@Provides offset: Int): ClockGraph
    }
}

@DependencyGraph
interface LabelGraph {
    val label: String

    @Provides fun label(): String = "real"
}

fun showClock(graph: ClockGraph) = println(graph.clock.now())

fun showLabel(graph: LabelGraph) = println(graph.label)

fun showFactory(factory: ClockGraph.Factory) = println(factory.create(1).clock.now())

class LabelHolder(val graph: LabelGraph)

fun dynamicGraphs() {
    showLabel(createGraph())
    showFactory(createGraphFactory())
    println(LabelHolder(createGraph()).graph.label)
    showLabel(createDynamicGraph<LabelGraph>(Labels))
    val fake: LabelGraph = createDynamicGraph(Labels)
    println(fake.label)
    showClock(createDynamicGraphFactory<ClockGraph.Factory>(FakeClocks("x")).create(2))
    showClock(createGraphFactory<ClockGraph.Factory>().create(3))
    val fakes = FakeClocks("held")
    showClock(createDynamicGraphFactory<ClockGraph.Factory>(fakes).create(4))
    val labels: Labels = Labels
    showLabel(createDynamicGraph<LabelGraph>(labels))
    showClock(clockWith(FakeClocks("passed")))
    // Type arguments and binding containers that only the types give.
    showLabel(createDynamicGraph(Labels))
    showFactory(createDynamicGraphFactory(FakeClocks("inferred")))
    showClock(createDynamicGraphFactory<ClockGraph.Factory>(fakeClocks()).create(6))
    showLabel(createDynamicGraph(heldLabels))
    println(dynamicLabel().label)
    println(createdLabel.label)
    println(LabelHolder(createDynamicGraph(Labels)).graph.label)
    // Generic binding containers, a graph class for each type.
    showLabel(createDynamicGraph<LabelGraph>(Fixed("boxed")))
    showLabel(createDynamicGraph<LabelGraph>(Fixed<String>("typed")))
    val fixedClock: Fixed<Clock> = Fixed(FakeClock("fixed"))
    showClock(createDynamicGraphFactory<ClockGraph.Factory>(fixedClock).create(7))
}

@BindingContainer
class Fixed<T>(private val value: T) {
    @Provides fun value(): T = value
}

fun clockWith(clocks: FakeClocks): ClockGraph = createDynamicGraphFactory<ClockGraph.Factory>(clocks).create(5)

fun fakeClocks() = FakeClocks("result")

val heldLabels = Labels

// Of the graph's type, as in kotlinc, not the generated class's.
fun dynamicLabel() = createDynamicGraph<LabelGraph>(heldLabels)

val createdLabel = createGraph<LabelGraph>()

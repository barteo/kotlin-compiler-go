package app

import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import dev.zacsweers.metro.BindingContainer
import dev.zacsweers.metro.ContributesTo
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.GraphExtension
import dev.zacsweers.metro.Includes
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.Named
import dev.zacsweers.metro.Provider
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.createGraph
import dev.zacsweers.metro.createGraphFactory

// Graphs whose supertypes are generic: their members' types are those of
// the type arguments.
interface Source<T> {
    val value: T
}

class GBox<T> @Inject constructor(val content: T)

class GHolder<T> @Inject constructor(val box: GBox<T>, val all: List<T>)

interface Boxes<T> {
    val box: GBox<T>
    fun holder(): GHolder<T>
    val boxProvider: Provider<GBox<T>>
    val lazyBox: Lazy<GBox<T>>
}

// Reached through two paths, Boxes<String> and StringSource.
interface StringSource : Source<String>

class GTarget<T> {
    @Inject lateinit var box: GBox<T>
    var named: T? = null

    @Inject fun take(@Named("other") value: T) {
        named = value
    }
}

interface Injects<T> {
    fun inject(target: GTarget<T>)
}

class Tagged<T> @AssistedInject constructor(@Assisted val tag: Int, val content: T)

@AssistedFactory
interface TaggedFactory<T> {
    fun create(tag: Int): Tagged<T>
}

abstract class GenericScope private constructor()

abstract class GenericChildScope private constructor()

@GraphExtension(GenericChildScope::class)
interface GenericChild : Source<Int> {
    @Provides fun number(text: String): Int = text.length

    @GraphExtension.Factory
    interface Factory {
        fun create(): GenericChild
    }
}

interface Lookup<T> {
    val found: GBox<T>
    val lazyFound: Lazy<GBox<T>>
}

// A contributed interface that isn't generic, whose supertype is.
@ContributesTo(GenericScope::class)
interface ContributedLookup : Lookup<Long>

@BindingContainer
class Pair2<A, B>(private val a: A, private val b: B) {
    @Provides fun first(): List<A> = listOf(a)
    @Provides fun both(): Map<A, B> = mapOf(a to b)
}

@DependencyGraph(GenericScope::class)
interface GenericGraph : Boxes<String>, StringSource, Injects<String>, GenericChild.Factory {
    val tagged: TaggedFactory<String>
    val pairs: Map<String, Long>

    @Provides fun text(): String = "text"
    @Provides @Named("other") fun other(): String = "other"
    @Provides fun number(): Long = 64L

    @DependencyGraph.Factory
    interface Factory {
        fun create(@Includes pair: Pair2<String, Long>): GenericGraph
    }
}

fun generics() {
    val graph = createGraphFactory<GenericGraph.Factory>().create(Pair2("p", 9L))
    println("${graph.value} ${graph.box.content} ${graph.holder().box.content} ${graph.holder().all}")
    println("${graph.boxProvider().content} ${graph.lazyBox.value.content} ${graph.pairs}")
    val target = GTarget<String>()
    graph.inject(target)
    println("${target.box.content} ${target.named}")
    val tagged = graph.tagged.create(3)
    println("${tagged.tag} ${tagged.content}")
    println(graph.create().value)
    val lookup = graph as ContributedLookup
    println("${lookup.found.content} ${lookup.lazyFound.value.content}")
}

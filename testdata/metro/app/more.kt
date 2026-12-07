@file:OptIn(ExperimentalMetroApi::class)

package app

import dev.zacsweers.metro.BindingContainer
import dev.zacsweers.metro.CloseableGraph
import dev.zacsweers.metro.ContributesTo
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.ExperimentalMetroApi
import dev.zacsweers.metro.GraphExtension
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.Named
import dev.zacsweers.metro.OnGraphClose
import dev.zacsweers.metro.OnGraphInit
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.createGraph
import dev.zacsweers.metro.createGraphFactory

// A graph factory that is an abstract class.
@DependencyGraph
interface FactoryClassGraph {
    val text: String

    @Provides fun text(n: Int): String = "factory class $n"

    @DependencyGraph.Factory
    abstract class Factory {
        abstract fun create(@Provides n: Int): FactoryClassGraph
    }
}

// @Provides extensions, in a graph, binding containers and a contributed
// interface, whose receivers are dependencies.
abstract class MoreScope private constructor()

@BindingContainer
object ExtObject {
    @Provides fun Long.char(): Char = 'c'

    @Provides val Short.byte: Byte get() = (this + 1).toByte()
}

@BindingContainer
class ExtClass {
    @Provides fun Char.chars(): CharSequence = "chars $this"
}

@ContributesTo(MoreScope::class)
interface ExtContributed {
    @Provides fun @receiver:Named("x") String.listed(): List<String> = listOf(this)
}

@DependencyGraph(MoreScope::class, bindingContainers = [ExtObject::class, ExtClass::class])
interface ExtGraph {
    val char: Char
    val flag: Boolean
    val byte: Byte
    val chars: CharSequence
    val listed: List<String>

    // An extension member, whose receiver plays no part.
    val Int.described: String

    @Provides fun n(): Int = 7

    @Provides fun l(): Long = 9L

    @Provides fun sh(): Short = 2

    @Provides fun describe(): String = "described"

    @Provides @Named("x") fun x(): String = "X"

    @Provides fun Int.flag(): Boolean = this > 3
}

// Graphs whose type createGraph and createGraphFactory infer.
@DependencyGraph
interface InferredGraph {
    val text: String

    @Provides fun text(): String = "inferred"

    companion object : InferredGraph by createGraph()
}

@DependencyGraph
interface InferredFactoryGraph {
    val n: Int

    @DependencyGraph.Factory
    interface Factory {
        fun create(@Provides n: Int): InferredFactoryGraph
    }
}

val inferred: InferredGraph = createGraph()

fun inferredFactory(): InferredFactoryGraph.Factory = createGraphFactory()

// A closeable graph, with lifecycle callbacks, and its extensions.
@Inject class Resource(val name: String)

@GraphExtension
interface Child : CloseableGraph {
    val resource: Resource

    @OnGraphInit fun childInit() {
        println("child init")
    }

    @OnGraphClose fun childClose(r: Resource) {
        println("child close ${r.name}")
    }

    @GraphExtension.Factory
    interface Factory {
        fun create(): Child
    }
}

@GraphExtension
interface PlainChild {
    val resource: Resource

    @GraphExtension.Factory
    abstract class Factory {
        abstract fun create(): PlainChild
    }
}

interface Lifecycle {
    @OnGraphInit fun inheritedInit() {
        println("inherited init")
    }
}

@DependencyGraph
interface CloseableAppGraph : CloseableGraph, Lifecycle {
    val resource: Resource
    val children: Child.Factory
    val plain: PlainChild.Factory

    @Provides fun name(): String = "res"

    @OnGraphInit fun init(r: Resource) {
        println("init ${r.name}")
    }

    @OnGraphClose fun fail() {
        println("close fails")
        throw IllegalStateException("failed")
    }

    @OnGraphClose fun close(name: String) {
        println("close $name")
    }
}

fun more() {
    println(createGraphFactory<FactoryClassGraph.Factory>().create(3).text)
    val ext = createGraph<ExtGraph>()
    println("${ext.char} ${ext.flag} ${ext.byte} ${ext.chars} ${ext.listed}")
    println(with(ext) { 1.described })
    println("${InferredGraph.text} ${inferred.text} ${inferredFactory().create(2).n}")
    val graph = createGraph<CloseableAppGraph>()
    val child = graph.children.create()
    val closedChild = graph.children.create()
    closedChild.close()
    closedChild.close()
    println(graph.plain.create().resource.name)
    try {
        graph.close()
    } catch (e: IllegalStateException) {
        println("caught ${e.message}")
    }
    graph.close()
    try {
        graph.plain.create()
    } catch (e: IllegalStateException) {
        println("caught ${e.message}")
    }
    println(child.resource.name)
}

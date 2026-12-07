package iapp

import dagger.Binds
import dagger.BindsInstance
import dagger.Component
import dagger.Module
import dagger.Provides
import dagger.Subcomponent
import dagger.assisted.Assisted
import dagger.assisted.AssistedFactory
import dagger.assisted.AssistedInject
import dagger.multibindings.ElementsIntoSet
import dagger.multibindings.IntoMap
import dagger.multibindings.IntoSet
import dagger.multibindings.Multibinds
import dagger.multibindings.StringKey
import dev.zacsweers.metro.createGraphFactory
import ilib.Clock
import ilib.Greeter
import ilib.LibModule
import javax.inject.Inject
import javax.inject.Named
import javax.inject.Provider
import javax.inject.Qualifier
import javax.inject.Scope
import javax.inject.Singleton

// A component written with Dagger's annotations, which Metro implements.
@Qualifier
annotation class Port

@Scope
annotation class RequestScope

interface Store {
    fun name(): String
}

@Singleton
class DiskStore @Inject constructor(private val clock: Clock) : Store {
    val id = created++

    override fun name() = "disk@${clock.now}"

    companion object {
        var created = 0
    }
}

@Module
abstract class StoreModule {
    @Binds
    abstract fun store(impl: DiskStore): Store

    @Multibinds
    abstract fun empty(): Set<Long>

    companion object {
        @Provides
        @Port
        fun port(): Int = 8080
    }
}

@Module(includes = [LibModule::class])
object PluginModule {
    @Provides
    @IntoSet
    fun a(): String = "a"

    @Provides
    @IntoSet
    fun b(): String = "b"

    @Provides
    @ElementsIntoSet
    fun more(): Set<String> = setOf("c", "d")

    @Provides
    @IntoMap
    @StringKey("one")
    fun one(): Int = 1

    @Provides
    @IntoMap
    @StringKey("two")
    fun two(): Int = 2
}

class Downloader @AssistedInject constructor(@Assisted private val url: String, private val store: Store) {
    fun run() = "$url via ${store.name()}"
}

@AssistedFactory
interface DownloaderFactory {
    fun create(url: String): Downloader
}

class Consumer @Inject constructor(
    val store: dagger.Lazy<Store>,
    val clock: Provider<Clock>,
    val jakartaClock: jakarta.inject.Provider<Clock>,
    val greeter: Greeter,
)

class Screen {
    @Inject
    lateinit var store: Store
    var port = 0

    @Inject
    fun takePort(@Port port: Int) {
        this.port = port
    }
}

@RequestScope
class RequestState @Inject constructor() {
    val id = created++

    companion object {
        var created = 0
    }
}

@RequestScope
@Subcomponent
interface RequestComponent {
    val state: RequestState
    val user: String
    val consumer: Consumer

    @Subcomponent.Factory
    interface Factory {
        fun create(@BindsInstance user: String): RequestComponent
    }
}

@Singleton
@Component(modules = [StoreModule::class, PluginModule::class])
interface AppComponent {
    val store: Store
    val strings: Set<String>
    val numbers: Map<String, Int>
    val numberProviders: Map<String, Provider<Int>>
    val empty: Set<Long>
    val consumer: Consumer
    val downloaders: DownloaderFactory
    val requests: RequestComponent.Factory

    @Port
    fun port(): Int

    @Named("owner")
    fun owner(): String

    fun inject(screen: Screen)

    @Component.Factory
    interface Factory {
        fun create(@BindsInstance @Named("owner") owner: String): AppComponent
    }
}

fun main() {
    val app = createGraphFactory<AppComponent.Factory>().create("ada")
    println(app.store.name())
    println(app.strings.sorted())
    println(app.numbers.toSortedMap())
    println(app.numberProviders.mapValues { it.value.get() }.toSortedMap())
    println(app.empty)
    val consumer = app.consumer
    val store = consumer.store.get()
    println("${store.name()} ${store === consumer.store.get()} ${store === app.store} ${DiskStore.created}")
    println("${consumer.clock.get() === consumer.jakartaClock.get()} ${consumer.greeter.greet("ada")}")
    println(app.downloaders.create("a.zip").run())
    val first = app.requests.create("bob")
    val second = app.requests.create("eve")
    println("${first.user} ${second.user} ${first.state === first.state} ${first.state.id} ${second.state.id}")
    println(first.consumer.greeter.greet(first.user))
    println("${app.port()} ${app.owner()}")
    val screen = Screen()
    app.inject(screen)
    println("${screen.store.name()} ${screen.port}")
    optional()
}

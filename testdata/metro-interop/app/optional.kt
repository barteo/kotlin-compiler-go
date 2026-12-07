package iapp

import dagger.BindsOptionalOf
import dagger.Component
import dagger.Module
import dagger.Provides
import dev.zacsweers.metro.MembersInjector
import dev.zacsweers.metro.createGraph
import java.util.Optional
import javax.inject.Inject
import javax.inject.Named

// Dagger's optional bindings, present or absent, and a request for
// Metro's MembersInjector.
@Module
interface OptionalModule {
    @BindsOptionalOf
    fun text(): String

    @BindsOptionalOf
    fun count(): Int

    @BindsOptionalOf
    @Named("absent")
    fun absent(): String
}

@Module
object TextModule {
    @Provides
    fun text(): String = "text"

    @Provides
    fun size(): Long = 4L
}

class Injected {
    @Inject
    lateinit var text: String
    var size = 0L

    @Inject
    fun size(size: Long) {
        this.size = size
    }
}

class UsesOptional @Inject constructor(val text: Optional<String>, @Named("absent") val absent: Optional<String>)

@Component(modules = [OptionalModule::class, TextModule::class])
interface OptionalComponent {
    val text: Optional<String>
    val count: Optional<Int>
    val user: UsesOptional
    val injector: MembersInjector<Injected>
}

fun optional() {
    val c = createGraph<OptionalComponent>()
    println("${c.text} ${c.count} ${c.user.text} ${c.user.absent}")
    val injected = Injected()
    c.injector.injectMembers(injected)
    println("${injected.text} ${injected.size}")
}

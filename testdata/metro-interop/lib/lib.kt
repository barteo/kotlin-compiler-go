package ilib

import dagger.Module
import dagger.Provides
import javax.inject.Inject
import javax.inject.Named
import javax.inject.Singleton

// A library that Metro compiled with Dagger's annotations.
@Singleton
class Clock @Inject constructor() {
    val now = 42
}

class Greeter @jakarta.inject.Inject constructor(@Named("greeting") private val greeting: String) {
    fun greet(name: String) = "$greeting, $name"
}

@Module
object LibModule {
    @Provides
    @Named("greeting")
    fun greeting(): String = "hello"
}

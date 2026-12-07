package app

import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.MembersInjector
import dev.zacsweers.metro.Named
import dev.zacsweers.metro.OptionalBinding
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.createGraph
import lib.LibPage
import lib.LibScreen

// Member injection into classes of the class path, and by a
// MembersInjector, and accessors whose default bodies apply where the
// graph has no binding.
@DependencyGraph
interface MembersGraph {
    val page: LibPage
    val cards: MembersInjector<Card>

    fun inject(screen: LibScreen)

    @OptionalBinding
    val maybeTitle: String get() = "none"

    @OptionalBinding
    fun maybeLong(): Long = -1L

    @Provides
    fun title(): String = "title"

    @Provides
    @Named("subtitle")
    fun subtitle(): String = "sub"

    @Provides
    @Named("width")
    fun width(): Int = 640

    @Provides
    fun n(): Int = 3
}

class Card {
    @Inject
    lateinit var title: String
    var width = 0

    @Inject
    fun measure(@Named("width") width: Int) {
        this.width = width
    }
}

fun classPathMembers() {
    val graph = createGraph<MembersGraph>()
    val screen = LibScreen()
    graph.inject(screen)
    println("${screen.show()} ${graph.page.show()}")
    val card = Card()
    graph.cards.injectMembers(card)
    println("${card.title} ${card.width} ${graph.maybeTitle} ${graph.maybeLong()}")
}

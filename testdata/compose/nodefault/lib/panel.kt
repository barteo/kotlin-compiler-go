// A library's interface compiled without JVM default methods, whose
// composables' bodies the classes that implement it call in its
// DefaultImpls class.
package ndlib

import androidx.compose.runtime.Composable
import lib.Text

interface Panel {
    val title: String

    @Composable
    fun Show(n: Int) {
        Text("panel $title $n")
    }

    @Composable
    fun Twice(n: Int, s: String = "d") {
        Show(n)
        Text("$title $s")
    }

    val label: String
        @Composable get() = "label $title"

    @Composable
    fun String.Tag(k: Int) {
        Text("$this tag $k $title")
    }
}

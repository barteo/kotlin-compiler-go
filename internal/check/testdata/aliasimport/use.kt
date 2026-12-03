// The warnings kotlinc 2.5.0 reports below, as TestWarningsAliasImport reads them.
// The file imports the class lib.Buffer, which another package's deprecated
// typealias of the same name expands to: its constructor calls name the class,
// not the typealias, as in Ktor's ktor-io.
package app

import app.core.canRead
import lib.Buffer

class Channel : Buffer() {
    private val read = Buffer()
    fun ok() = read.canRead()
}

fun newBuffer(): Buffer = Buffer()

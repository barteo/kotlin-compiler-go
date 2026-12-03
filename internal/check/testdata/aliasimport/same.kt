// The file is in the package of the deprecated typealias Buffer, but imports
// the class lib.Buffer, which the simple name then names: Buffer.create()
// calls its companion's function without a warning, as kotlinx-datetime's
// Instant.fromEpochSeconds does.
package app.core

import lib.Buffer

fun created(): Buffer = Buffer.create()
val companion = Buffer

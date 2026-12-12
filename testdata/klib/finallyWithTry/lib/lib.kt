package lib

import java.io.Closeable

// Closes in a try of its own, which a jump out of block runs.
inline fun <T : Closeable?, R> T.closing(block: (T) -> R): R {
    try {
        return block(this)
    } finally {
        if (this != null) {
            try {
                close()
            } catch (e: Throwable) {
                println("close failed: ${e.message}")
            }
        }
    }
}

// As kotlin-stdlib 2.0's use: the exception's close failure is suppressed.
inline fun <T : Closeable?, R> T.useOld(block: (T) -> R): R {
    var exception: Throwable? = null
    try {
        return block(this)
    } catch (e: Throwable) {
        exception = e
        throw e
    } finally {
        when {
            this == null -> {}
            exception == null -> close()
            else ->
                try {
                    close()
                } catch (closeException: Throwable) {
                    exception.addSuppressed(closeException)
                }
        }
    }
}

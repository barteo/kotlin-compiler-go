// A top-level property of type Nothing: its file's facade fails to
// initialize, and its getter returns the field's Void.

val topNever: Nothing = run { throw IllegalStateException("topNever") }

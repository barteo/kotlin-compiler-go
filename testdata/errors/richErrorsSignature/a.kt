// kotlinc: -XXLanguage:+RichErrors -Xallow-kotlin-package
// kotlinc 2.5.0's checks accept a union type in a signature, but its JVM
// back end fails on it when it writes the declaration's metadata.
error class NotFound

fun find(key: String): String | NotFound = if (key.isEmpty()) NotFound() else key // ERROR the JVM back end can't write a union type

fun use() = find("a")|.length

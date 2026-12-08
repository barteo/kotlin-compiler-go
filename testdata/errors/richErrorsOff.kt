// Without -XXLanguage:+RichErrors, as kotlinc, error classes, union types
// and |. are reported as an unsupported feature.
error class NotFound // ERROR The feature "rich errors" is unsupported

fun f(x: String | NotFound) { // ERROR The feature "rich errors" is unsupported
    x|.length // ERROR The feature "rich errors" is unsupported
}

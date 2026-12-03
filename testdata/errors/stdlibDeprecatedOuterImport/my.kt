// An import doesn't hide a class deprecated with level HIDDEN: importing
// a class nested in it, at any depth, is DEPRECATION_ERROR, as with one
// deprecated with level ERROR (ReportDeprecationsOfOuterImportedClasses).
package my

@Deprecated("", level = DeprecationLevel.ERROR)
class ForError { class Nested1 { class Nested2 } }

@Deprecated("", level = DeprecationLevel.HIDDEN)
class ForHidden { class Nested4 { class Nested5 } }

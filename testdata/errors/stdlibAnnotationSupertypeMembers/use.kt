// A class that inherits from an annotation class is an error, but not one
// that leaves its members unimplemented: to kotlinc the annotation's
// supertype is kotlin.Annotation, which has none, not
// java.lang.annotation.Annotation and its annotationType().
class C : J // ERROR inheriting an annotation class is prohibited

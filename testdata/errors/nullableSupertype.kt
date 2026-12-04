interface Foo
typealias F = Foo?

class Direct : Foo? // ERROR a supertype cannot be nullable
class ThroughAlias : F // ERROR supertypes through typealias cannot be nullable

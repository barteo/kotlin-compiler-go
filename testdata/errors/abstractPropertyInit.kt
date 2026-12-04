abstract class A {
    abstract val x: Int = 1 // ERROR an abstract property cannot have an initializer
    abstract var y: Int
        private set // ERROR private setters are not allowed for abstract properties
    private abstract var z: Int // ERROR is incompatible with
}

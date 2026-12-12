package a

class B(x: String)
private typealias A2 = B
private typealias A3 = B

fun A3(x: Any) = "OK"

val inFile: B = A3("")

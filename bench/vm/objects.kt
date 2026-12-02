// Allocation: small objects, a linked list, data classes in a set, and
// interface dispatch. The memory benchmark.
interface Shape {
    fun area(): Double
}

class Circle(val r: Double) : Shape {
    override fun area() = 3.0 * r * r
}

class Rect(val w: Double, val h: Double) : Shape {
    override fun area() = w * h
}

class Node(val value: Int, val next: Node?)

data class Point(val x: Int, val y: Int)

fun main() {
    val start = System.nanoTime()
    var head: Node? = null
    for (i in 0 until 1_000_000) head = Node(i, head)
    var sum = 0L
    var n = head
    while (n != null) {
        sum += n.value
        n = n.next
    }
    val shapes = ArrayList<Shape>()
    for (i in 0 until 300_000) shapes.add(if (i % 3 == 0) Circle(i % 10 + 1.0) else Rect(i % 7 + 1.0, 2.0))
    var area = 0.0
    for (s in shapes) area += s.area()
    val points = HashSet<Point>()
    for (i in 0 until 200_000) points.add(Point(i % 500, i % 300))
    val ns = System.nanoTime() - start
    println("$sum ${area.toLong()} ${points.size}")
    System.err.println("bench-ns $ns")
}

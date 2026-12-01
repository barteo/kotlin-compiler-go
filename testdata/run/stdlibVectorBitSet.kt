import java.util.BitSet
import java.util.Stack
import java.util.Vector

fun main() {
    val v = Vector<String>()
    v.addElement("a"); v.add("b"); v.insertElementAt("c", 1)
    println("$v ${v.elementAt(1)} ${v.firstElement()} ${v.lastElement()} ${v.indexOf("b", 1)}")
    val e = v.elements()
    val sb = StringBuilder()
    while (e.hasMoreElements()) sb.append(e.nextElement())
    println(sb)
    v.removeElementAt(0); v.setSize(4)
    println("$v ${v.size}")

    val s = Stack<Int>()
    s.push(1); s.push(2); s.push(3)
    println("${s.peek()} ${s.search(1)} ${s.pop()} $s ${s.empty()}")
    try { Stack<Int>().pop() } catch (x: java.util.EmptyStackException) { println("empty: $x") }

    val b = BitSet()
    b.set(1); b.set(5, 9); b.flip(6); b.set(100)
    println("$b ${b.cardinality()} ${b.length()} ${b.nextSetBit(2)} ${b.nextClearBit(5)} ${b.previousSetBit(99)}")
    val c = BitSet.valueOf(longArrayOf(0b1011L))
    c.and(b)
    println("$c ${c.toLongArray().toList()} ${b.get(5, 9)} ${b.toByteArray().toList()} ${c.intersects(b)}")
    println(c == BitSet.valueOf(byteArrayOf(2)))

    val accents = Regex("\\p{InCombiningDiacriticalMarks}+")
    println(accents.replace("cafe\u0301 cre\u0300me", ""))
}

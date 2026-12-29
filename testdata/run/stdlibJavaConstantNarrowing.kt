// A Java class's constant is not null, so a?.b == C says that a isn't null.
import javax.xml.XMLConstants

class Node(val prefix: String?, val data: String?)

fun unequal(n: Node?): String? {
    if (n?.prefix != XMLConstants.XML_NS_PREFIX) return "no"
    return n.data
}

fun equal(n: Node?): Int = if (XMLConstants.XML_NS_PREFIX == n?.prefix) n.data!!.length else -1

fun main() {
    for (n in listOf(Node("xml", "data"), Node("x", "data"), null)) println("${unequal(n)} ${equal(n)}")
}

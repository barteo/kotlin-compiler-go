package q

class Style(val size: Int = 12, val bold: Boolean = false) {
    fun copy(size: Int = this.size, bold: Boolean = this.bold) = Style(size, bold)

    override fun toString() = "Style($size, $bold)"
}

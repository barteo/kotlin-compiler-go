fun g(xs: List<String>): Int {
    val byLength = xs.groupBy { it.length }
    val lengths = xs.mapNotNull { s ->
        s.length.takeIf { it > 1 }
    }
    return byLength.size + lengths.sum()
}

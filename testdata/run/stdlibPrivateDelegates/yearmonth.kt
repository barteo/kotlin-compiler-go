package app

private val isoFormat by lazy { "yyyy-MM" }

fun yearMonth() = isoFormat

class YearMonth {
    override fun toString() = "YearMonth($isoFormat)"
}

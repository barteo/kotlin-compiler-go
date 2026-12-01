// JARS: jsoup-1.15.3.jar
import org.jsoup.Jsoup

fun main() {
    val doc = Jsoup.parse("<html><head><title>T</title></head><body><p class=a>Hello <b>world</b></p><a href='/x'>link</a></body></html>", "http://example.com/")
    println(doc.title())
    println(doc.select("p.a").text())
    println(doc.select("a").first()!!.absUrl("href"))
    println(doc.body().children().size)
}

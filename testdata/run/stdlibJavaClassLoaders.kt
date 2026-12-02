// Class loaders: a ClassLoader subclass that defines classes from bytes,
// URLClassLoaders over a directory and a jar, their resources, and which
// loader a class reports. The classes' bytes are javac's (--release 11,
// -g:none) of small Java classes that aren't on the class path.

import java.io.File
import java.net.URL
import java.net.URLClassLoader
import java.util.Base64
import java.util.function.Supplier
import java.util.jar.JarEntry
import java.util.jar.JarOutputStream

private const val BASE1 = "yv66vgAAADcAKAoAAgADBwAEDAAFAAYBABBqYXZhL2xhbmcvT2JqZWN0AQAGPGluaXQ+AQADKClWCgACAAgMAAkACgEACGdldENsYXNzAQATKClMamF2YS9sYW5nL0NsYXNzOwoADAANBwAODAAPABABAA9qYXZhL2xhbmcvQ2xhc3MBAAdnZXROYW1lAQAUKClMamF2YS9sYW5nL1N0cmluZzsSAAAAEgwAEwAUAQAXbWFrZUNvbmNhdFdpdGhDb25zdGFudHMBACYoTGphdmEvbGFuZy9TdHJpbmc7KUxqYXZhL2xhbmcvU3RyaW5nOwcAFgEABUJhc2UxAQAEQ29kZQEAAmhpAQAQQm9vdHN0cmFwTWV0aG9kcwgAGwEACWhpIGZyb20gAQ8GAB0KAB4AHwcAIAwAEwAhAQAkamF2YS9sYW5nL2ludm9rZS9TdHJpbmdDb25jYXRGYWN0b3J5AQCYKExqYXZhL2xhbmcvaW52b2tlL01ldGhvZEhhbmRsZXMkTG9va3VwO0xqYXZhL2xhbmcvU3RyaW5nO0xqYXZhL2xhbmcvaW52b2tlL01ldGhvZFR5cGU7TGphdmEvbGFuZy9TdHJpbmc7W0xqYXZhL2xhbmcvT2JqZWN0OylMamF2YS9sYW5nL2ludm9rZS9DYWxsU2l0ZTsBAAxJbm5lckNsYXNzZXMHACQBACVqYXZhL2xhbmcvaW52b2tlL01ldGhvZEhhbmRsZXMkTG9va3VwBwAmAQAeamF2YS9sYW5nL2ludm9rZS9NZXRob2RIYW5kbGVzAQAGTG9va3VwACEAFQACAAAAAAACAAEABQAGAAEAFwAAABEAAQABAAAABSq3AAGxAAAAAAABABgAEAABABcAAAAZAAEAAQAAAA0qtgAHtgALugARAACwAAAAAAACABkAAAAIAAEAHAABABoAIgAAAAoAAQAjACUAJwAZ"
private const val GREETER1 = "yv66vgAAADcAFgoAAgADBwAEDAAFAAYBAAVCYXNlMQEABjxpbml0PgEAAygpVgoACAAJBwAKDAALAAwBAAhHcmVldGVyMQEAAmhpAQAUKClMamF2YS9sYW5nL1N0cmluZzsKAAgADgwADwAMAQADZ2V0BwARAQAbamF2YS91dGlsL2Z1bmN0aW9uL1N1cHBsaWVyAQAEQ29kZQEAFCgpTGphdmEvbGFuZy9PYmplY3Q7AQAJU2lnbmF0dXJlAQA4TEJhc2UxO0xqYXZhL3V0aWwvZnVuY3Rpb24vU3VwcGxpZXI8TGphdmEvbGFuZy9TdHJpbmc7PjsAIQAIAAIAAQAQAAAAAwABAAUABgABABIAAAARAAEAAQAAAAUqtwABsQAAAAAAAQAPAAwAAQASAAAAEQABAAEAAAAFKrYAB7AAAAAAEEEADwATAAEAEgAAABEAAQABAAAABSq2AA2wAAAAAAABABQAAAACABU="
private const val GREETER2 = "yv66vgAAADcATwoAAgADBwAEDAAFAAYBABBqYXZhL2xhbmcvT2JqZWN0AQAGPGluaXQ+AQADKClWBwAIAQAIR3JlZXRlcjIIAAoBAA0vZ3JlZXRpbmcudHh0CgAMAA0HAA4MAA8AEAEAD2phdmEvbGFuZy9DbGFzcwEAE2dldFJlc291cmNlQXNTdHJlYW0BACkoTGphdmEvbGFuZy9TdHJpbmc7KUxqYXZhL2lvL0lucHV0U3RyZWFtOwgAEgEAB25vdGhpbmcHABQBABBqYXZhL2xhbmcvU3RyaW5nCgAWABcHABgMABkAGgEAE2phdmEvaW8vSW5wdXRTdHJlYW0BAAxyZWFkQWxsQnl0ZXMBAAQoKVtCCAAcAQAFVVRGLTgKABMAHgwABQAfAQAXKFtCTGphdmEvbGFuZy9TdHJpbmc7KVYKABMAIQwAIgAjAQAEdHJpbQEAFCgpTGphdmEvbGFuZy9TdHJpbmc7EgAAACUMACYAJwEAF21ha2VDb25jYXRXaXRoQ29uc3RhbnRzAQAmKExqYXZhL2xhbmcvU3RyaW5nOylMamF2YS9sYW5nL1N0cmluZzsKABYAKQwAKgAGAQAFY2xvc2UHACwBABNqYXZhL2xhbmcvVGhyb3dhYmxlCgArAC4MAC8AMAEADWFkZFN1cHByZXNzZWQBABgoTGphdmEvbGFuZy9UaHJvd2FibGU7KVYHADIBABNqYXZhL2lvL0lPRXhjZXB0aW9uCgAxADQMADUAIwEACHRvU3RyaW5nCgAHADcMADgAIwEAA2dldAcAOgEAG2phdmEvdXRpbC9mdW5jdGlvbi9TdXBwbGllcgEABENvZGUBAA1TdGFja01hcFRhYmxlAQAUKClMamF2YS9sYW5nL09iamVjdDsBAAlTaWduYXR1cmUBAENMamF2YS9sYW5nL09iamVjdDtMamF2YS91dGlsL2Z1bmN0aW9uL1N1cHBsaWVyPExqYXZhL2xhbmcvU3RyaW5nOz47AQAQQm9vdHN0cmFwTWV0aG9kcwgAQgEAEEdyZWV0ZXIyIHJlYWRzIAEPBgBECgBFAEYHAEcMACYASAEAJGphdmEvbGFuZy9pbnZva2UvU3RyaW5nQ29uY2F0RmFjdG9yeQEAmChMamF2YS9sYW5nL2ludm9rZS9NZXRob2RIYW5kbGVzJExvb2t1cDtMamF2YS9sYW5nL1N0cmluZztMamF2YS9sYW5nL2ludm9rZS9NZXRob2RUeXBlO0xqYXZhL2xhbmcvU3RyaW5nO1tMamF2YS9sYW5nL09iamVjdDspTGphdmEvbGFuZy9pbnZva2UvQ2FsbFNpdGU7AQAMSW5uZXJDbGFzc2VzBwBLAQAlamF2YS9sYW5nL2ludm9rZS9NZXRob2RIYW5kbGVzJExvb2t1cAcATQEAHmphdmEvbGFuZy9pbnZva2UvTWV0aG9kSGFuZGxlcwEABkxvb2t1cAAhAAcAAgABADkAAAADAAEABQAGAAEAOwAAABEAAQABAAAABSq3AAGxAAAAAAABADgAIwABADsAAADAAAQABAAAAEsSBxIJtgALTCvHAAgSEacAE7sAE1krtgAVEhu3AB22ACC6ACQAAE0rxgAHK7YAKCywTSvGABArtgAopwAJTiwttgAtLL9MK7YAM7AABAAIACcAMQArADYAOgA9ACsAAAAvAEUAMQAxAEUARQAxAAEAPAAAAEMAB/wAEQcAFk8HABP8AA0HABP/AAEAAgcABwcAFgABBwAr/wALAAMHAAcHABYHACsAAQcAKwX/AAEAAQcABwABBwAxEEEAOAA9AAEAOwAAABEAAQABAAAABSq2ADawAAAAAAADAD4AAAACAD8AQAAAAAgAAQBDAAEAQQBJAAAACgABAEoATABOABk="
private const val BASE3 = "yv66vgAAADcAKAoAAgADBwAEDAAFAAYBABBqYXZhL2xhbmcvT2JqZWN0AQAGPGluaXQ+AQADKClWCgACAAgMAAkACgEACGdldENsYXNzAQATKClMamF2YS9sYW5nL0NsYXNzOwoADAANBwAODAAPABABAA9qYXZhL2xhbmcvQ2xhc3MBAAdnZXROYW1lAQAUKClMamF2YS9sYW5nL1N0cmluZzsSAAAAEgwAEwAUAQAXbWFrZUNvbmNhdFdpdGhDb25zdGFudHMBACYoTGphdmEvbGFuZy9TdHJpbmc7KUxqYXZhL2xhbmcvU3RyaW5nOwcAFgEABUJhc2UzAQAEQ29kZQEAAmhpAQAQQm9vdHN0cmFwTWV0aG9kcwgAGwEAEkJhc2UzIHNheXMgaGkgdG8gAQ8GAB0KAB4AHwcAIAwAEwAhAQAkamF2YS9sYW5nL2ludm9rZS9TdHJpbmdDb25jYXRGYWN0b3J5AQCYKExqYXZhL2xhbmcvaW52b2tlL01ldGhvZEhhbmRsZXMkTG9va3VwO0xqYXZhL2xhbmcvU3RyaW5nO0xqYXZhL2xhbmcvaW52b2tlL01ldGhvZFR5cGU7TGphdmEvbGFuZy9TdHJpbmc7W0xqYXZhL2xhbmcvT2JqZWN0OylMamF2YS9sYW5nL2ludm9rZS9DYWxsU2l0ZTsBAAxJbm5lckNsYXNzZXMHACQBACVqYXZhL2xhbmcvaW52b2tlL01ldGhvZEhhbmRsZXMkTG9va3VwBwAmAQAeamF2YS9sYW5nL2ludm9rZS9NZXRob2RIYW5kbGVzAQAGTG9va3VwACEAFQACAAAAAAACAAEABQAGAAEAFwAAABEAAQABAAAABSq3AAGxAAAAAAABABgAEAABABcAAAAZAAEAAQAAAA0qtgAHtgALugARAACwAAAAAAACABkAAAAIAAEAHAABABoAIgAAAAoAAQAjACUAJwAZ"
private const val GREETER3 = "yv66vgAAADcAFgoAAgADBwAEDAAFAAYBAAVCYXNlMwEABjxpbml0PgEAAygpVgoACAAJBwAKDAALAAwBAAhHcmVldGVyMwEAAmhpAQAUKClMamF2YS9sYW5nL1N0cmluZzsKAAgADgwADwAMAQADZ2V0BwARAQAbamF2YS91dGlsL2Z1bmN0aW9uL1N1cHBsaWVyAQAEQ29kZQEAFCgpTGphdmEvbGFuZy9PYmplY3Q7AQAJU2lnbmF0dXJlAQA4TEJhc2UzO0xqYXZhL3V0aWwvZnVuY3Rpb24vU3VwcGxpZXI8TGphdmEvbGFuZy9TdHJpbmc7PjsAIQAIAAIAAQAQAAAAAwABAAUABgABABIAAAARAAEAAQAAAAUqtwABsQAAAAAAAQAPAAwAAQASAAAAEQABAAEAAAAFKrYAB7AAAAAAEEEADwATAAEAEgAAABEAAQABAAAABSq2AA2wAAAAAAABABQAAAACABU="

fun bytesOf(s: String): ByteArray = Base64.getDecoder().decode(s)

class MapLoader(private val classes: Map<String, ByteArray>) : ClassLoader(ClassLoader.getSystemClassLoader()) {
    val found = mutableListOf<String>()
    override fun findClass(name: String): Class<*> {
        val b = classes[name] ?: throw ClassNotFoundException(name)
        found.add(name)
        return defineClass(name, b, 0, b.size)
    }
    fun define(name: String?, b: ByteArray): Class<*> = defineClass(name, b, 0, b.size)
    fun loaded(name: String): Class<*>? = findLoadedClass(name)
}

fun greet(c: Class<*>): Any? = (c.getDeclaredConstructor().newInstance() as Supplier<*>).get()

// attempt prints what f returns or throws; the message only if withMessage,
// since some name a loader by its identity hash.
fun attempt(what: String, withMessage: Boolean = true, f: () -> Any?) {
    try {
        println("$what: ${f()}")
    } catch (e: Throwable) {
        println("$what: ${e.javaClass.name}" + if (withMessage) ": ${e.message}" else "")
    }
}

fun mapLoader() {
    println("-- ClassLoader subclass")
    val l = MapLoader(mapOf("Base1" to bytesOf(BASE1), "Greeter1" to bytesOf(GREETER1)))
    println("parent is system: ${l.parent === ClassLoader.getSystemClassLoader()}")
    println("name: ${l.name}")
    val g = l.loadClass("Greeter1")
    println("loaded ${g.name}, found ${l.found}")
    println(greet(g))
    println("loader: ${g.classLoader === l}, super's: ${g.superclass.classLoader === l}")
    println("again: ${l.loadClass("Greeter1") === g}")
    println("forName: ${Class.forName("Greeter1", true, l) === g}")
    println("findLoadedClass: ${l.loaded("Greeter1") === g} ${l.loaded("Nope")}")
    attempt("missing") { l.loadClass("Nope") }
    attempt("wrong name") { l.define("Other", bytesOf(BASE1)) }
    attempt("duplicate", false) { l.define("Base1", bytesOf(BASE1)) }
    attempt("java package") { l.define("java.lang.Mine", bytesOf(BASE1)) }
    attempt("bad bytes", false) { l.define(null, byteArrayOf(1, 2, 3, 4, 5, 6, 7, 8, 9, 10)).name }
    val named = object : ClassLoader("mine", null) {}
    println("named: ${named.name} ${named.parent}")
    println("named loads String: ${named.loadClass("java.lang.String") === String::class.java}")
}

fun dirLoader(dir: File) {
    println("-- URLClassLoader over a directory")
    File(dir, "Greeter2.class").writeBytes(bytesOf(GREETER2))
    File(dir, "greeting.txt").writeText("hello from a file\n")
    val base = dir.toURI().toURL().toString()
    val l = URLClassLoader(arrayOf(dir.toURI().toURL()), null)
    println("urls: ${l.urLs.map { it.toString() == base }}")
    val g = l.loadClass("Greeter2")
    println("loader: ${g.classLoader === l}")
    println(greet(g))
    val u = l.getResource("greeting.txt")!!
    println("resource: ${u.protocol} ${u.toString().removePrefix(base)}")
    println("stream: ${l.getResourceAsStream("greeting.txt")!!.readBytes().decodeToString().trim()}")
    println("resources: ${l.getResources("greeting.txt").toList().size}")
    println("no resource: ${l.getResource("nope.txt")} ${l.getResourceAsStream("nope.txt")}")
    attempt("missing") { l.loadClass("Greeter9") }
    l.close()
}

fun jarLoader(dir: File) {
    println("-- URLClassLoader over a jar")
    val jar = File(dir, "lib.jar")
    JarOutputStream(jar.outputStream()).use { out ->
        for ((name, data) in listOf("Base3.class" to bytesOf(BASE3), "Greeter3.class" to bytesOf(GREETER3), "inner/data.txt" to "jar data\n".toByteArray())) {
            out.putNextEntry(JarEntry(name))
            out.write(data)
            out.closeEntry()
        }
    }
    val l = URLClassLoader.newInstance(arrayOf(jar.toURI().toURL()))
    println("parent is system: ${l.parent === ClassLoader.getSystemClassLoader()}")
    val g = Class.forName("Greeter3", false, l)
    println("loader: ${g.classLoader === l}, super's: ${g.superclass.classLoader === l}")
    println(greet(g))
    val u = l.getResource("inner/data.txt")!!
    println("resource: ${u.protocol} ${u.toString().substringAfter("!")}")
    println("stream: ${u.openStream().readBytes().decodeToString().trim()}")
    println("class resource: ${l.getResource("Base3.class") != null}")
    l.close()
}

fun identities() {
    println("-- getClassLoader")
    val system = ClassLoader.getSystemClassLoader()
    println("String: ${String::class.java.classLoader}")
    println("IntArray: ${IntArray::class.java.classLoader}")
    println("this program: ${MapLoader::class.java.classLoader === system}")
    println("its array: ${Array<MapLoader>::class.java.classLoader === system}")
    println("context: ${Thread.currentThread().contextClassLoader === system}")
    val l = URLClassLoader(arrayOf<URL>())
    Thread.currentThread().contextClassLoader = l
    var seen: ClassLoader? = null
    val th = Thread { seen = Thread.currentThread().contextClassLoader }
    th.start()
    th.join()
    println("context set: ${Thread.currentThread().contextClassLoader === l}, inherited: ${seen === l}")
    Thread.currentThread().contextClassLoader = system
    println("system resource: ${ClassLoader.getSystemResource("nope.txt")}")
}

fun main() {
    val dir = kotlin.io.path.createTempDirectory("loaders").toFile()
    try {
        mapLoader()
        dirLoader(dir)
        jarLoader(dir)
        identities()
    } finally {
        dir.deleteRecursively()
    }
}

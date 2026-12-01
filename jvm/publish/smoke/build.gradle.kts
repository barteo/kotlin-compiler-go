// Smoke test of kc's published artifacts (jvm/publish): a Kotlin/JVM project that depends on
// io.github.barteo.kc:kc-aa and the host's libkc natives jar by their coordinates, and runs
// KcStandalone over fixture/, Kotlin sources detekt's rules find issues in (Smoke.kt):
//
//   gradle -p jvm/publish/smoke run        in a JVM of its own, without -Dkc.lib or LD_PRELOAD
//   gradle -p jvm/publish/smoke daemon     in the Gradle daemon, as a worker without isolation,
//                                          three times: twice in one class loader and once in
//                                          a new one, which shares the library the first loaded;
//                                          then three sessions at once, the first in another new
//                                          one, as a build's concurrent detekt tasks open theirs
//
//   -Pkc.version=V   the version (default: jvm/kc-aa/build/publish/version.txt)
//   -Pkc.repo=DIR    resolve kc's artifacts from DIR instead of mavenLocal (settings.gradle.kts)
import java.net.URLClassLoader
import java.util.Locale
import javax.inject.Inject

plugins {
    kotlin("jvm") version "2.5.0-RC2"
    application
}

val kcVersion = providers.gradleProperty("kc.version").orNull
    ?: file("../../kc-aa/build/publish/version.txt").takeIf { it.isFile }?.readText()?.trim()
    ?: error("no version: pass -Pkc.version")

/** The host's platform as libkc's classifiers name it (KcLibrary.platform). */
val platform: String = run {
    val os = System.getProperty("os.name").lowercase(Locale.ROOT).let {
        when {
            it.startsWith("linux") -> "linux"
            it.startsWith("mac") -> "macos"
            it.startsWith("windows") -> "windows"
            else -> it
        }
    }
    val arch = when (val a = System.getProperty("os.arch").lowercase(Locale.ROOT)) {
        "amd64", "x86_64" -> "x86_64"
        "aarch64", "arm64" -> "aarch64"
        else -> a
    }
    "$os-$arch"
}

dependencies {
    implementation("io.github.barteo.kc:kc-aa:$kcVersion")
    runtimeOnly("io.github.barteo.kc:libkc:$kcVersion:natives-$platform")
}

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

kotlin {
    compilerOptions {
        jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
        listOf("KaExperimentalApi", "KaImplementationDetail", "KaNonPublicApi", "KaIdeApi", "KaPlatformInterface")
            .forEach { optIn.add("org.jetbrains.kotlin.analysis.api.$it") }
    }
}

val fixture = rootDir.resolve("fixture")
val stdlib = configurations.runtimeClasspath.map { cp -> cp.files.first { it.name.matches(Regex("kotlin-stdlib-[0-9].*\\.jar")) } }
// The JDK the build runs on, which runs the smoke test too.
val jdkHome = providers.provider { File(System.getProperty("java.home")) }

application {
    mainClass.set("SmokeKt")
}

tasks.named<JavaExec>("run") {
    // detekt's run.sh gives detekt 8 MB stacks; kc-aa's own threads have 16 MB.
    jvmArgs("-Xss8m")
    argumentProviders.add(CommandLineArgumentProvider {
        listOf(fixture.path, jdkHome.get().path, stdlib.get().path)
    })
    environment.remove("LD_PRELOAD")
    doFirst {
        check(System.getProperty("kc.lib") == null) { "kc.lib is set" }
    }
}

// The daemon run: the worker loads the smoke test's classes and runtime class path in a class
// loader kept by class path in a static, as KSP's Gradle plugin keeps KSP's.
interface SmokeParameters : WorkParameters {
    val classpath: ConfigurableFileCollection
    val args: ListProperty<String>
    /** SmokeKt's function to call: smoke, or smokeConcurrently. */
    val entry: Property<String>
}

object Loaders {
    val byClasspath = HashMap<String, ClassLoader>()
}

abstract class SmokeWork : WorkAction<SmokeParameters> {
    override fun execute() {
        val urls = parameters.classpath.files.map { it.toURI().toURL() }
        val loader = synchronized(Loaders) {
            Loaders.byClasspath.getOrPut(urls.joinToString()) {
                URLClassLoader(urls.toTypedArray(), ClassLoader.getPlatformClassLoader())
            }
        }
        println("daemon pid ${ProcessHandle.current().pid()}, LD_PRELOAD=${System.getenv("LD_PRELOAD") ?: ""}, " +
            "loader ${System.identityHashCode(loader)}")
        val previous = Thread.currentThread().contextClassLoader
        Thread.currentThread().contextClassLoader = loader
        try {
            val result = Class.forName("SmokeKt", true, loader).getMethod(parameters.entry.get(), Array<String>::class.java)
                .invoke(null, parameters.args.get().toTypedArray()) as IntArray
            check(result[0] > 0 && result[1] > 0) { "FAIL: ${result.toList()}" }
        } finally {
            Thread.currentThread().contextClassLoader = previous
        }
    }
}

abstract class SmokeInDaemon : DefaultTask() {
    @get:Inject abstract val workers: WorkerExecutor
    @get:Classpath abstract val classpath: ConfigurableFileCollection
    @get:Input abstract val smokeArgs: ListProperty<String>
    @get:Input abstract val entry: Property<String>

    init {
        outputs.upToDateWhen { false }
        entry.convention("smoke")
    }

    @TaskAction
    fun run() {
        workers.noIsolation().submit(SmokeWork::class.java) {
            classpath.from(this@SmokeInDaemon.classpath)
            args.set(smokeArgs)
            entry.set(this@SmokeInDaemon.entry)
        }
    }
}

val fixtureArgs = providers.provider { listOf(fixture.path, jdkHome.get().path, stdlib.get().path) }
val extraDir = layout.buildDirectory.dir("extra")
val daemon1 by tasks.registering(SmokeInDaemon::class) {
    classpath.from(sourceSets.main.map { it.runtimeClasspath })
    smokeArgs.set(fixtureArgs)
}
val daemon2 by tasks.registering(SmokeInDaemon::class) {
    mustRunAfter(daemon1)
    classpath.from(sourceSets.main.map { it.runtimeClasspath })
    smokeArgs.set(fixtureArgs)
}
val daemon3 by tasks.registering(SmokeInDaemon::class) {
    mustRunAfter(daemon2)
    // Another class path, so another class loader.
    classpath.from(sourceSets.main.map { it.runtimeClasspath }, extraDir)
    smokeArgs.set(fixtureArgs)
    doFirst { extraDir.get().asFile.mkdirs() }
}
val concurrentDir = layout.buildDirectory.dir("concurrent")
val daemon4 by tasks.registering(SmokeInDaemon::class) {
    mustRunAfter(daemon3)
    // A class loader of its own, whose IntelliJ application the three sessions are the first to use.
    classpath.from(sourceSets.main.map { it.runtimeClasspath }, concurrentDir)
    smokeArgs.set(fixtureArgs)
    entry.set("smokeConcurrently")
    doFirst { concurrentDir.get().asFile.mkdirs() }
}
tasks.register("daemon") {
    dependsOn(daemon1, daemon2, daemon3, daemon4)
}

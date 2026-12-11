// Smoke test of io.github.barteo.kc:kc-aa-standalone (jvm/publish): the test of
// jvm/kc-aa-standalone (test/StandaloneTest.kt), a tool built on JetBrains' standalone session
// builder, run on a class path that Gradle resolves from two coordinates, kc-aa-standalone and
// the host's libkc natives jar, as a detekt user would declare them. The tool keeps JetBrains'
// surface jars, which kc-aa-standalone brings, and none of JetBrains' implementation jars is
// there: the test checks both.
//
//   gradle -p jvm/publish/standalone-smoke run
//
//   -Pkc.version=V   the version (default: jvm/kc-aa/build/publish/version.txt)
//   -Pkc.repo=DIR    resolve kc's artifacts from DIR instead of mavenLocal (settings.gradle.kts)
import java.util.Locale

plugins {
    kotlin("jvm") version "2.5.0"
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

val test = rootDir.resolve("../../kc-aa-standalone/test")

// The test's library module: a Kotlin library, compiled here.
val fixtureLib by sourceSets.creating {
    kotlin.srcDir(test.resolve("lib"))
}

sourceSets.main {
    kotlin.srcDir(test)
    kotlin.exclude("lib/**", "src/**")
}

dependencies {
    implementation("io.github.barteo.kc:kc-aa-standalone:$kcVersion")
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

val fixtureLibJar by tasks.registering(Jar::class) {
    archiveFileName.set("fixture-lib.jar")
    destinationDirectory.set(layout.buildDirectory.dir("fixture"))
    from(fixtureLib.output)
}
val stdlib = configurations.runtimeClasspath.map { cp -> cp.files.first { it.name.matches(Regex("kotlin-stdlib-[0-9].*\\.jar")) } }
// The JDK the build runs on, which runs the test too.
val jdkHome = providers.provider { File(System.getProperty("java.home")) }

application {
    mainClass.set("StandaloneTestKt")
}

tasks.named<JavaExec>("run") {
    dependsOn(fixtureLibJar)
    jvmArgs("-Xss8m")
    argumentProviders.add(CommandLineArgumentProvider {
        listOf(test.resolve("src").path, jdkHome.get().path, fixtureLibJar.get().archiveFile.get().asFile.path, stdlib.get().path)
    })
    environment.remove("LD_PRELOAD")
    doFirst {
        println("class path: " + classpath.files.joinToString(" ") { it.name })
    }
}

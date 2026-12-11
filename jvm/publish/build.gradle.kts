// Publishes kc's Analysis API as Maven artifacts (docs/analysis-api.md, "Published artifacts"):
//
//   io.github.barteo.kc:kc-aa:<version>                        kc's Analysis API (jvm/kc-aa)
//   io.github.barteo.kc:kc-aa-standalone:<version>             JetBrains' standalone session builder on kc
//                                                              (jvm/kc-aa-standalone)
//   io.github.barteo.kc:kc-aa-api:<version>                    the Analysis API 2.5.0 it implements (jvm/aa-api)
//   io.github.barteo.kc:libkc:<version>:natives-<os>-<arch>    libkc for one platform (jvm/libkc)
//
// It compiles nothing: jvm/kc-aa/package.sh builds the files, and this build gives them
// coordinates, POMs and Gradle module metadata, signs them and writes them to a repository.
//
//   jvm/kc-aa/package.sh
//   gradle -p jvm/publish publishToMavenLocal          # ~/.m2, for jvm/publish/smoke
//   gradle -p jvm/publish publishAllPublicationsToStagingRepository   # build/staging, for central.sh
//
//   -Pkc.files=DIR   package.sh's output (default ../kc-aa/build/publish)
//   -Pkc.version=V   the version (default DIR/version.txt)
//
// The signing key comes from the environment, as in the release workflow: SIGNING_KEY (an
// armored PGP secret key) and SIGNING_PASSWORD. Without it, or with an empty one, which is what
// GitHub Actions gives for a secret that isn't there, nothing is signed, which is fine for
// mavenLocal and not for Maven Central.
//
// kc-aa-api's module metadata declares the capabilities of JetBrains' analysis-api-for-ide and
// analysis-api-platform-interface-for-ide artifacts, which hold the same classes: a build that
// gets both from its dependencies fails with a capability conflict rather than having two
// copies of the Analysis API on its class path.

plugins {
    `maven-publish`
    signing
}

val files = file(providers.gradleProperty("kc.files").getOrElse("../kc-aa/build/publish"))
val kcVersion = providers.gradleProperty("kc.version").orNull
    ?: files.resolve("version.txt").takeIf { it.isFile }?.readText()?.trim()
    ?: error("no version: run jvm/kc-aa/package.sh, or pass -Pkc.version")
val kotlinVersion = "2.5.0"
// The fastutil kc-aa-standalone depends on: the version jvm/kc-aa-standalone/build.sh tests it with.
val fastutilVersion = file("../kc-aa-standalone/build.sh").readLines()
    .firstNotNullOfOrNull { Regex("^FASTUTIL_VERSION=(.+)$").find(it)?.groupValues?.get(1) }
    ?: error("no FASTUTIL_VERSION in jvm/kc-aa-standalone/build.sh")

group = "io.github.barteo.kc"
version = kcVersion

fun f(name: String) = files.resolve(name).also { require(it.isFile) { "$it is missing: run jvm/kc-aa/package.sh" } }

// The javadoc jar Maven Central asks for: a README that points at the sources jar.
val javadocReadme = layout.buildDirectory.file("javadoc/README.md")
val writeJavadocReadme by tasks.registering {
    val out = javadocReadme
    outputs.file(out)
    doLast {
        out.get().asFile.writeText(
            "kc's Analysis API (https://github.com/barteo/kotlin-compiler-go) has no Javadoc; see the sources jar " +
                "and docs/analysis-api.md.\n"
        )
    }
}
// One javadoc jar per publication: a file that two publications share would have one
// signature file that both sign.
fun readmeJar(name: String) = tasks.register<Jar>("${name}Jar") {
    archiveFileName.set("$name.jar")
    destinationDirectory.set(layout.buildDirectory.dir("readme-jars"))
    from(writeJavadocReadme)
    isPreserveFileTimestamps = false
    isReproducibleFileOrder = true
}

// Software components with module metadata, made of the prebuilt jars.
val componentFactory = (project as org.gradle.api.internal.project.ProjectInternal)
    .services.get(SoftwareComponentFactory::class.java)

fun variant(name: String, usage: String, deps: List<String>, capabilities: List<String>, artifact: File) =
    configurations.create(name) {
        isCanBeConsumed = true
        isCanBeResolved = false
        attributes {
            attribute(Usage.USAGE_ATTRIBUTE, objects.named(usage))
            attribute(Category.CATEGORY_ATTRIBUTE, objects.named(Category.LIBRARY))
            attribute(LibraryElements.LIBRARY_ELEMENTS_ATTRIBUTE, objects.named(LibraryElements.JAR))
            attribute(Bundling.BUNDLING_ATTRIBUTE, objects.named(Bundling.EXTERNAL))
            attribute(TargetJvmVersion.TARGET_JVM_VERSION_ATTRIBUTE, 17)
        }
        deps.forEach { dependencies.add(project.dependencies.create(it)) }
        capabilities.forEach { outgoing.capability(it) }
        outgoing.artifact(artifact)
    }

fun component(
    name: String,
    jar: File,
    api: List<String>,
    runtime: List<String>,
    capabilities: List<String> = emptyList(),
): SoftwareComponent {
    val own = if (capabilities.isEmpty()) emptyList() else listOf("io.github.barteo.kc:$name:$kcVersion") + capabilities
    val apiElements = variant("${name}ApiElements", Usage.JAVA_API, api, own, jar)
    val runtimeElements = variant("${name}RuntimeElements", Usage.JAVA_RUNTIME, api + runtime, own, jar)
    return componentFactory.adhoc(name).apply {
        addVariantsFromConfiguration(apiElements) { mapToMavenScope("compile") }
        addVariantsFromConfiguration(runtimeElements) { mapToMavenScope("runtime") }
    }.also { components.add(it) }
}

// kc-aa's dependencies: what jvm/kc-aa/build.sh compiles it against and jvm/detekt runs it
// with, but for KSP's, which only its KSP backend uses, on a class path of its own (kc-ksp).
val kcAa = component(
    "kc-aa", f("kc-aa.jar"),
    api = listOf(
        "io.github.barteo.kc:kc-aa-api:$kcVersion",
        "org.jetbrains.kotlin:kotlin-compiler:$kotlinVersion",
    ),
    runtime = listOf(
        "org.jetbrains.kotlin:kotlin-stdlib:$kotlinVersion",
        "org.jetbrains.kotlin:kotlin-reflect:$kotlinVersion",
        "org.jetbrains.kotlinx:kotlinx-coroutines-core-jvm:1.8.0",
        "org.jetbrains:annotations:23.0.0",
        "com.github.ben-manes.caffeine:caffeine:2.9.3",
    ),
)
// kc-aa-standalone's: kc-aa, and JetBrains' standalone session builder, whose implementation it
// is, so that a tool that swaps JetBrains' implementation jars for kc's declares this one
// coordinate and libkc's natives. fastutil is the whole of the library, of which kotlin-compiler
// bundles a part: JetBrains' IntelliJ API jar, which comes with the builder, uses classes of it
// that part lacks, and that JetBrains' implementation jars bundle.
val kcAaStandalone = component(
    "kc-aa-standalone", f("kc-aa-standalone.jar"),
    api = listOf(
        "io.github.barteo.kc:kc-aa:$kcVersion",
        "org.jetbrains.kotlin:kotlin-compiler:$kotlinVersion",
        "org.jetbrains.kotlin:kotlin-analysis-api-standalone-surface:$kotlinVersion",
    ),
    runtime = listOf(
        "it.unimi.dsi:fastutil:$fastutilVersion",
    ),
)
val kcAaApi = component(
    "kc-aa-api", f("kc-aa-api.jar"),
    api = listOf("org.jetbrains.kotlin:kotlin-compiler:$kotlinVersion"),
    runtime = listOf(
        "org.jetbrains.kotlin:kotlin-stdlib:$kotlinVersion",
        "com.github.ben-manes.caffeine:caffeine:2.9.3",
    ),
    capabilities = listOf(
        "org.jetbrains.kotlin:analysis-api-for-ide:$kotlinVersion",
        "org.jetbrains.kotlin:analysis-api-platform-interface-for-ide:$kotlinVersion",
    ),
)

val natives = files.resolve("natives").listFiles { f -> f.name.matches(Regex("libkc-natives-.+\\.jar")) }
    ?.sortedBy { it.name }.orEmpty()
require(natives.isNotEmpty()) { "no natives jars in $files/natives: run jvm/kc-aa/package.sh" }

fun MavenPom.common(what: String, about: String) {
    name.set(what)
    description.set(about)
    url.set("https://github.com/barteo/kotlin-compiler-go")
    licenses {
        license {
            name.set("The Apache License, Version 2.0")
            url.set("https://www.apache.org/licenses/LICENSE-2.0.txt")
            distribution.set("repo")
        }
    }
    developers {
        developer {
            id.set("barteo")
            name.set("barteo")
            url.set("https://github.com/barteo")
        }
    }
    scm {
        url.set("https://github.com/barteo/kotlin-compiler-go")
        connection.set("scm:git:https://github.com/barteo/kotlin-compiler-go.git")
        developerConnection.set("scm:git:ssh://git@github.com/barteo/kotlin-compiler-go.git")
    }
}

publishing {
    publications {
        create<MavenPublication>("kcAa") {
            artifactId = "kc-aa"
            from(kcAa)
            artifact(f("kc-aa-sources.jar")) { classifier = "sources" }
            artifact(readmeJar("kc-aa-javadoc")) { classifier = "javadoc" }
            pom.common(
                "kc-aa",
                "kc's implementation of the Kotlin Analysis API $kotlinVersion, answered by the kc compiler through " +
                    "libkc. Add io.github.barteo.kc:libkc:$kcVersion:natives-<os>-<arch> for the platform it runs on.",
            )
        }
        create<MavenPublication>("kcAaStandalone") {
            artifactId = "kc-aa-standalone"
            from(kcAaStandalone)
            artifact(f("kc-aa-standalone-sources.jar")) { classifier = "sources" }
            artifact(readmeJar("kc-aa-standalone-javadoc")) { classifier = "javadoc" }
            pom.common(
                "kc-aa-standalone",
                "The implementation of the Kotlin Analysis API's standalone session builder " +
                    "(buildStandaloneAnalysisAPISession, kotlin-analysis-api-standalone-surface $kotlinVersion) on kc-aa: " +
                    "in place of JetBrains' implementation jars, it runs a tool built on that builder on kc. Add " +
                    "io.github.barteo.kc:libkc:$kcVersion:natives-<os>-<arch> for the platform it runs on.",
            )
        }
        create<MavenPublication>("kcAaApi") {
            artifactId = "kc-aa-api"
            from(kcAaApi)
            artifact(f("kc-aa-api-sources.jar")) { classifier = "sources" }
            artifact(readmeJar("kc-aa-api-javadoc")) { classifier = "javadoc" }
            pom.common(
                "kc-aa-api",
                "The Kotlin Analysis API $kotlinVersion (analysis-api, analysis-internal-utils, " +
                    "analysis-api-platform-interface), built unshaded from JetBrains/kotlin's sources against " +
                    "kotlin-compiler for kc-aa. Not a JetBrains artifact; see META-INF/NOTICE.",
            )
        }
        create<MavenPublication>("libkc") {
            artifactId = "libkc"
            artifact(readmeJar("libkc"))
            natives.forEach { jar ->
                artifact(jar) { classifier = "natives-" + jar.name.removePrefix("libkc-natives-").removeSuffix(".jar") }
            }
            artifact(f("libkc-sources.jar")) { classifier = "sources" }
            artifact(readmeJar("libkc-javadoc")) { classifier = "javadoc" }
            pom.common(
                "libkc",
                "kc's analysis as a JNI library, which kc-aa loads: one jar per platform, classifier " +
                    "natives-<os>-<arch> (linux, macos, windows; x86_64, aarch64). Built from cmd/libkc.",
            )
        }
    }
    repositories {
        maven {
            name = "staging"
            url = uri(layout.buildDirectory.dir("staging"))
        }
    }
}

signing {
    val key = providers.environmentVariable("SIGNING_KEY").orNull?.takeIf { it.isNotBlank() }
    if (key != null) {
        useInMemoryPgpKeys(key, providers.environmentVariable("SIGNING_PASSWORD").orNull ?: "")
        sign(publishing.publications)
    }
}

// A Gradle build that runs a tool built on JetBrains' standalone session builder on kc, as
// detekt's would, by depending on io.github.barteo.kc:kc-aa-standalone and the host's libkc
// natives jar by their coordinates (build.gradle.kts). -Pkc.repo=DIR resolves kc's artifacts
// from a Maven repository directory (jvm/publish's build/staging) instead of mavenLocal.
// MAVEN_REPO, as the scripts in jvm/ take it, replaces Maven Central with a mirror.
pluginManagement {
    repositories {
        System.getenv("MAVEN_REPO")?.let { maven { url = uri(it) } }
        gradlePluginPortal()
        mavenCentral()
    }
}

dependencyResolutionManagement {
    repositories {
        val repo = providers.gradleProperty("kc.repo").orNull
        if (repo != null) {
            maven { url = java.io.File(repo).toURI() }
        } else {
            mavenLocal {
                content { includeGroup("io.github.barteo.kc") }
            }
        }
        System.getenv("MAVEN_REPO")?.let { maven { url = uri(it) } } ?: mavenCentral()
    }
}

rootProject.name = "kc-aa-standalone-smoke"

// A Gradle build that depends on kc's published artifacts by their coordinates, as detekt's
// would (jvm/publish/build.gradle.kts). -Pkc.repo=DIR resolves them from a Maven repository
// directory (jvm/publish's build/staging) instead of mavenLocal. MAVEN_REPO, as the scripts
// in jvm/ take it, replaces Maven Central with a mirror.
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

rootProject.name = "kc-aa-smoke"

package io.github.barteo.kc.aa

import com.intellij.openapi.project.Project
import org.jetbrains.kotlin.analysis.api.projectStructure.KaModule
import org.jetbrains.kotlin.config.JvmTarget
import org.jetbrains.kotlin.config.LanguageVersionSettings
import org.jetbrains.kotlin.config.LanguageVersionSettingsImpl
import org.jetbrains.kotlin.platform.TargetPlatform
import org.jetbrains.kotlin.platform.jvm.JvmPlatforms
import java.io.File

/**
 * The module kc analyzes, whoever asks: KSP's configuration (KcBackend,
 * in kc-aa-ksp.jar) or a linter's ([KcStandalone]). Nothing in kc-aa is
 * KSP's, so that a client without KSP on its class path can use it.
 */
class KcModuleConfig(
    val moduleName: String,
    /** The roots of the Kotlin sources. */
    val sourceRoots: List<File>,
    /** The roots of the Java sources; a module without any isn't a JVM one ([jvm]). */
    val javaSourceRoots: List<File> = emptyList(),
    val libraries: List<File> = emptyList(),
    /** The libraries whose internal declarations the module sees. */
    val friends: List<File> = emptyList(),
    val jdkHome: File? = null,
    val jvmTarget: String? = null,
    /** The module's -opt-in markers. */
    val optIns: List<String> = emptyList(),
    val languageVersionSettings: LanguageVersionSettings = LanguageVersionSettingsImpl.DEFAULT,
    /** Whether the module is a JVM one, whose Java sources and class path the IntelliJ environment reads. */
    val jvm: Boolean = true,
    /**
     * The module's multiplatform fragments, if it has them: each source
     * root's, as Gradle's multiplatform compilations have them. Without
     * them, the module is one platform compilation.
     */
    val fragments: List<KcFragment> = emptyList(),
) {
    /**
     * The module's source roots: Kotlin and Java sources are read from each
     * of them, whichever list names it, as stock KSP's source module does.
     */
    val allSourceRoots: List<File> get() = (sourceRoots + javaSourceRoots).distinct()
}

/**
 * A source set of a multiplatform module: common, jvm and so on. Its files
 * are those under [roots], and it refines the fragments [refines] names,
 * whose expect declarations it sees in place of the actual ones it
 * doesn't, as K2 checks each fragment.
 */
data class KcFragment(val name: String, val roots: List<File>, val refines: List<String> = emptyList()) {
    companion object {
        /**
         * The fragments [spec] describes, as -Ddetekt.fragments does:
         * `common=DIR;jvm=DIR:common`, each fragment's name, its root and
         * the names of the fragments it refines, `;` between fragments.
         */
        fun parse(spec: String?): List<KcFragment> =
            spec.orEmpty().split(';').filter { it.isNotBlank() }.map { f ->
                val (name, rest) = f.split('=', limit = 2)
                val parts = rest.split(':')
                KcFragment(name.trim(), listOf(File(parts[0])), parts.drop(1).filter { it.isNotBlank() })
            }
    }
}

/**
 * Which of a module's [KcFragment]s each file is in, and what each one
 * sees: itself and the fragments it refines, directly or not.
 */
internal class KcFragments(fragments: List<KcFragment>) {
    private val roots: List<Pair<String, Int>> = fragments.flatMapIndexed { i, f ->
        f.roots.map { it.canonicalPath.trimEnd(File.separatorChar) + File.separator to i }
    }.sortedByDescending { it.first.length }
    private val sees: List<Set<Int>> = fragments.indices.map { k ->
        val byName = fragments.withIndex().associate { (i, f) -> f.name to i }
        val seen = linkedSetOf(k)
        val work = ArrayDeque(listOf(k))
        while (work.isNotEmpty()) for (r in fragments[work.removeLast()].refines) {
            val j = byName[r] ?: continue
            if (seen.add(j)) work.add(j)
        }
        seen
    }
    private val byPath = java.util.concurrent.ConcurrentHashMap<String, Int>()

    /** The fragment of the file at [path], -1 for none: the one with the longest root above it. */
    fun of(path: String): Int = byPath.getOrPut(path) {
        val p = File(path).canonicalPath
        roots.firstOrNull { p.startsWith(it.first) }?.second ?: -1
    }

    /** Whether code in the file at [useSite] sees the declarations of the file at [declaration]. */
    fun sees(useSite: String, declaration: String): Boolean {
        val u = of(useSite)
        val d = of(declaration)
        return u < 0 || d < 0 || d in sees[u]
    }
}

/** The module kc analyzes. */
internal class KcModule(override val project: Project, private val config: KcModuleConfig) : StubKaSourceModule() {
    override val name: String get() = config.moduleName
    override val targetPlatform: TargetPlatform
        get() = config.jvmTarget?.let(JvmTarget::fromString)
            ?.let(JvmPlatforms::jvmPlatformByTargetVersion) ?: JvmPlatforms.defaultJvmPlatform
    override val languageVersionSettings: LanguageVersionSettings get() = config.languageVersionSettings
    override val directRegularDependencies: List<KaModule> get() = emptyList()
    override val directDependsOnDependencies: List<KaModule> get() = emptyList()
    override val directFriendDependencies: List<KaModule> get() = emptyList()
    override val transitiveDependsOnDependencies: List<KaModule> get() = emptyList()
    override fun toString() = "KcModule($name)"
}

/**
 * The module of every library symbol: kc puts the whole class path, JDK
 * included, in one.
 */
internal class KcLibraryModule(override val project: Project, private val config: KcModuleConfig) : StubKaLibraryModule() {
    override val libraryName: String get() = "kc-libraries"
    override val binaryRoots: Collection<java.nio.file.Path> get() = config.libraries.map { it.toPath() }
    override val isSdk: Boolean get() = false
    override val librarySources get() = null
    override val targetPlatform: TargetPlatform get() = JvmPlatforms.defaultJvmPlatform
    override val directRegularDependencies: List<KaModule> get() = emptyList()
    override val directDependsOnDependencies: List<KaModule> get() = emptyList()
    override val directFriendDependencies: List<KaModule> get() = emptyList()
    override val transitiveDependsOnDependencies: List<KaModule> get() = emptyList()
    override fun toString() = "KcLibraryModule"
}

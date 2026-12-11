package io.github.barteo.kc.aa.standalone

import com.intellij.openapi.Disposable
import com.intellij.openapi.project.Project
import com.intellij.openapi.util.Key
import com.intellij.psi.PsiJavaFile
import io.github.barteo.kc.aa.KcModuleConfig
import io.github.barteo.kc.aa.KcStandalone
import org.jetbrains.kotlin.analysis.api.KaExperimentalApi
import org.jetbrains.kotlin.analysis.api.platform.projectStructure.KotlinProjectStructureProvider
import org.jetbrains.kotlin.analysis.api.projectStructure.KaLibraryModule
import org.jetbrains.kotlin.analysis.api.projectStructure.KaLibrarySourceModule
import org.jetbrains.kotlin.analysis.api.projectStructure.KaModule
import org.jetbrains.kotlin.analysis.api.projectStructure.KaSourceModule
import org.jetbrains.kotlin.analysis.api.standalone.base.projectStructure.KotlinStaticProjectStructureProvider
import org.jetbrains.kotlin.config.AnalysisFlags
import org.jetbrains.kotlin.platform.jvm.JdkPlatform
import org.jetbrains.kotlin.psi.KtFile
import java.io.File
import java.nio.file.Path

/**
 * kc's sessions of the projects that JetBrains' standalone session builder
 * (`buildStandaloneAnalysisAPISession`, kotlin-analysis-api-standalone-surface)
 * builds, when kc-aa-standalone is its implementation.
 *
 * The builder registers the modules it was given (`buildKtModuleProvider`)
 * as the project's [KotlinStaticProjectStructureProvider], and then the
 * services of `FirStandaloneServiceRegistrar`, kc's, which calls [attach].
 * That opens kc's session ([KcStandalone.attach]) over the project's source
 * module: its Kotlin and Java files, its libraries and friend libraries,
 * the JDK of its SDK module, its JVM target and its language version
 * settings. kc starts checking the module right away, in the background,
 * while the client goes on, and the first `analyze` call waits for it.
 *
 * kc analyzes one module. A project with more than one source module is
 * analyzed as one module of all their files, with all their libraries.
 */
object KcStandaloneSessions {
    private val SESSION = Key.create<KcStandalone.Session>("kc.standalone.session")

    /**
     * kc's session of [project], a project JetBrains' builder built, for a
     * client that wants what kc says about the sources beyond the Analysis
     * API: the errors kc found ([KcStandalone.Session.diagnostics]) and how
     * far its types go in each file ([KcStandalone.Session.fileStatus]).
     */
    @JvmStatic
    fun session(project: Project): KcStandalone.Session? = project.getUserData(SESSION)

    /** Opens kc's session over the module structure registered in [project], until [disposable] is disposed. */
    @JvmStatic
    fun attach(project: Project, disposable: Disposable) {
        val structure = project.getService(KotlinProjectStructureProvider::class.java) as? KotlinStaticProjectStructureProvider
            ?: error("kc: the project has no static module structure: build its modules with buildKtModuleProvider")
        val sources = structure.allModules.filterIsInstance<KaSourceModule>()
        require(sources.isNotEmpty()) { "kc: the project has no source module" }
        val files = { sources.flatMap { m -> roots(m).filterIsInstance<KtFile>() } }
        val session = KcStandalone.attach(disposable, project, config(sources), files)
        project.putUserData(SESSION, session)
    }

    @OptIn(KaExperimentalApi::class)
    private fun roots(m: KaSourceModule) = m.psiRoots

    /** The module kc checks: [sources]' files and dependencies. */
    internal fun config(sources: List<KaSourceModule>): KcModuleConfig {
        val main = sources.first()
        val files = sources.flatMap(::roots).mapNotNull { it.virtualFile?.path?.let(::File) }
        val kotlin = files.filter { it.extension == "kt" || it.extension == "kts" }
        val java = sources.flatMap(::roots).filterIsInstance<PsiJavaFile>().mapNotNull { it.virtualFile?.path?.let(::File) }
        val dependencies = transitiveDependencies(sources)
        val sdk = dependencies.filterIsInstance<KaLibraryModule>().filter { it.isSdk }
        val libraries = dependencies.mapNotNull { (it as? KaLibraryModule) ?: (it as? KaLibrarySourceModule)?.binaryLibrary }
            .filter { !it.isSdk }
        val friends = sources.flatMap { it.directFriendDependencies }.filterIsInstance<KaLibraryModule>()
        val lvs = main.languageVersionSettings
        return KcModuleConfig(
            moduleName = main.name,
            sourceRoots = kotlin.distinct(),
            javaSourceRoots = java.distinct(),
            libraries = libraries.flatMap { it.binaryRoots }.map(Path::toFile).distinct(),
            friends = friends.flatMap { it.binaryRoots }.map(Path::toFile).distinct(),
            jdkHome = sdk.firstNotNullOfOrNull { jdkHome(it.binaryRoots) },
            jvmTarget = main.targetPlatform.componentPlatforms.filterIsInstance<JdkPlatform>().firstOrNull()?.targetVersion?.description,
            optIns = lvs.getFlag(AnalysisFlags.optIn),
            languageVersionSettings = lvs,
        )
    }

    /** Every module [sources] depend on, directly or not, the source modules themselves left out. */
    private fun transitiveDependencies(sources: List<KaSourceModule>): List<KaModule> {
        val seen = LinkedHashSet<KaModule>()
        val work = ArrayDeque<KaModule>(sources)
        while (work.isNotEmpty()) {
            val m = work.removeFirst()
            for (d in m.directRegularDependencies + m.directFriendDependencies + m.directDependsOnDependencies) {
                if (seen.add(d)) work.add(d)
            }
        }
        return seen.filter { it !in sources }
    }

    /**
     * The JDK home of an SDK module's [roots], as `addBinaryRootsFromJdkHome`
     * adds them: `<home>!/<module>` for a JDK with modules, the jars of
     * `<home>/jre/lib` or `<home>/lib` for one without.
     */
    internal fun jdkHome(roots: Collection<Path>): File? {
        for (r in roots) {
            val s = r.toString()
            if ("!" in s) return File(s.substringBefore("!"))
        }
        for (r in roots) {
            var d: File? = r.toFile().parentFile
            while (d != null) {
                if (File(d, "release").isFile || File(d, "bin/java").isFile || File(d, "bin/java.exe").isFile) {
                    // A JRE inside a JDK 8 (<jdk>/jre) has a bin/java too: its JDK is the home.
                    val parent = d.parentFile
                    return if (d.name == "jre" && parent != null && File(parent, "lib").isDirectory) parent else d
                }
                d = d.parentFile
            }
        }
        return null
    }
}

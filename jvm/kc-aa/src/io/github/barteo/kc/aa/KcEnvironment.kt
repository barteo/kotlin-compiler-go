package io.github.barteo.kc.aa

import com.intellij.codeInsight.CustomExceptionHandler
import com.intellij.core.CoreApplicationEnvironment
import com.intellij.diagnostic.PluginException
import com.intellij.diagnostic.PluginProblemReporter
import com.intellij.openapi.Disposable
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.fileEditor.impl.LoadTextUtil
import com.intellij.openapi.util.Disposer
import com.intellij.openapi.vfs.VirtualFile
import com.intellij.psi.PsiElementFinder
import com.intellij.psi.PsiFile
import com.intellij.psi.PsiManager
import com.intellij.psi.impl.PsiManagerEx
import org.jetbrains.kotlin.analysis.api.platform.modification.KotlinModificationTrackerFactory
import org.jetbrains.kotlin.analysis.api.session.KaSessionProvider
import org.jetbrains.kotlin.cli.extensionsStorage
import org.jetbrains.kotlin.cli.jvm.compiler.EnvironmentConfigFiles
import org.jetbrains.kotlin.cli.jvm.compiler.KotlinCoreEnvironment
import org.jetbrains.kotlin.cli.jvm.config.addJavaSourceRoots
import org.jetbrains.kotlin.cli.jvm.config.addJvmClasspathRoots
import org.jetbrains.kotlin.compiler.plugin.CompilerPluginRegistrar
import org.jetbrains.kotlin.config.CompilerConfiguration
import org.jetbrains.kotlin.config.JVMConfigurationKeys
import java.io.File

/**
 * The IntelliJ project a session analyzes in, and the [KcSessionProvider]
 * registered in it: a [KcEnvironment] kc builds, or a project a client
 * built ([KcAttachedProject]), such as the one JetBrains' standalone
 * session builder makes (kc-aa-standalone).
 */
internal interface KcHost {
    val project: com.intellij.openapi.project.Project
    val provider: KcSessionProvider

    /** The PSI of [vf]. */
    fun psiFile(vf: VirtualFile): PsiFile?

    fun dispose()
}

/**
 * A project a client built and owns: kc registers its session provider in
 * it, and parses nothing itself. Disposing of it leaves the project to its
 * owner.
 */
internal class KcAttachedProject(override val project: com.intellij.openapi.project.Project) : KcHost {
    override val provider = KcSessionProvider(project)
    private val psiManager = PsiManager.getInstance(project)

    init {
        project.javaClass.getMethod("registerService", Class::class.java, Any::class.java)
            .invoke(project, KaSessionProvider::class.java, provider)
        KcEnvironment.registerApplicationParts()
    }

    override fun psiFile(vf: VirtualFile): PsiFile? = psiManager.findFile(vf)

    override fun dispose() {}
}

/**
 * An IntelliJ environment for KSP runs of one configuration, kept across
 * the runs of a process (a Gradle daemon): its PSI of the files the runs
 * read stays parsed, and [psiFile] parses a file again only when its text
 * has changed. It owns its disposable, not the run's. One session uses it
 * at a time ([KcEnvironments.acquire]).
 */
internal class KcEnvironment(
    val key: String,
    config: KcModuleConfig,
    /** Whether its Kotlin files' trees are built from kc's parse ([KcPsiBuilder]): a linter's. */
    private val kcTrees: Boolean = false,
) : KcHost {
    private val disposable: Disposable = Disposer.newDisposable("kc environment")

    val env: KotlinCoreEnvironment = run {
        val conf = CompilerConfiguration()
        conf.extensionsStorage = CompilerPluginRegistrar.ExtensionStorage()
        if (config.jvm) {
            // KSP reads Java sources through Java PSI, which resolves their
            // names (annotation classes, constants) against the class path
            // and the other Java sources, and it reads library class files
            // (checked exceptions, member order, backing fields, Java
            // annotation defaults) through the Java file manager, which
            // must give PSI-backed classes (JavaClassImpl).
            // A build passes paths that need not exist (an output directory
            // nothing is written to, a source set without sources). The
            // environment reports a missing root as an error; stock KSP
            // leaves it out.
            conf.addJvmClasspathRoots((config.libraries + config.friends).distinct().filter { it.exists() })
            config.jdkHome?.let { conf.put(JVMConfigurationKeys.JDK_HOME, it) }
            // A Java source root is a directory or a Java file: a linter's
            // source roots can be Kotlin files, which the environment's
            // Java classpath asserts aren't roots (with -ea, as in tests).
            conf.addJavaSourceRoots(config.allSourceRoots.filter { it.isDirectory || (it.isFile && it.extension == "java") })
            conf.put(JVMConfigurationKeys.USE_PSI_CLASS_FILES_READING, true)
        }
        KotlinCoreEnvironment.createForProduction(disposable, conf, EnvironmentConfigFiles.JVM_CONFIG_FILES)
    }

    override val project get() = env.project
    override val provider = KcSessionProvider(project)
    private val psiManager = PsiManager.getInstance(project)
    val kotlinClasses = KcKotlinClassFinder(psiManager)

    init {
        // MockProject.registerService, called reflectively: kotlinc can't see
        // MockProject's supertypes in kotlin-compiler's IntelliJ core.
        val register = project.javaClass.getMethod("registerService", Class::class.java, Any::class.java)
        register.invoke(project, KaSessionProvider::class.java, provider)
        register.invoke(project, KotlinModificationTrackerFactory::class.java, KcModificationTrackers)
        PsiElementFinder.EP.getPoint(project).registerExtension(kotlinClasses, disposable)
        registerApplicationParts()
    }

    /** How many files [psiFile] parsed again because their text changed, and how many it reused. */
    var reparsed = 0
    var reused = 0

    /**
     * The PSI of [vf]: the one parsed before if the file's text is the
     * same, or a new one. A file whose text changed gets a new view
     * provider, so its old PSI (and the old round's symbols over it) are
     * left as they were.
     */
    override fun psiFile(vf: VirtualFile): PsiFile? {
        val fm = (psiManager as PsiManagerEx).fileManager
        val cached = fm.findCachedViewProvider(vf)
        // The file's bytes, compared with those its PSI was parsed from:
        // cheaper than decoding its text again.
        val bytes = vf.contentsToByteArray()
        if (cached != null) {
            val same = parsedBytes[vf]?.contentEquals(bytes)
                ?: (cached.contents.toString() == LoadTextUtil.loadText(vf).toString())
            if (same) {
                reused++
                parsedBytes[vf] = bytes
                return psiManager.findFile(vf)
            }
            fm.setViewProvider(vf, null)
            reparsed++
        }
        parsedBytes[vf] = bytes
        if (kcTrees && KcPsiBuilder.enabled && vf.extension == "kt") fm.setViewProvider(vf, KcViewProvider(psiManager, vf))
        return psiManager.findFile(vf)
    }

    /** The bytes each file's PSI was parsed from, as [psiFile] last read them. */
    private val parsedBytes = HashMap<VirtualFile, ByteArray>()

    /** A round kept for a later update of the same check, with its model's handle, which the environment owns. */
    class KeptRound(val round: KcRound, val handle: Long, val diagnostics: List<KcDiagnostic>, val reparsed: Int)

    /**
     * The last rounds built in this environment, by their models' checks
     * (Go's Model.Check), least recently used first: an update that gets
     * one of these checks back uses its round again, if [psiFile] has
     * parsed no file again since, so that its PSI is the files' PSI.
     */
    private val rounds = LinkedHashMap<Long, KeptRound>()

    /** The checks of the rounds an update may use again. */
    fun reusableChecks(): List<Long> = rounds.filterValues { it.reparsed == reparsed }.keys.toList()

    /** The round kept for [check], now the most recently used. */
    fun reuse(check: Long): KeptRound {
        val k = rounds.remove(check) ?: error("kc: no round kept for check $check")
        rounds[check] = k
        return k
    }

    /** Keeps [round] for later updates of [check], dropping the least recently used beyond [KEEP_ROUNDS]. */
    fun keep(check: Long, round: KcRound, handle: Long, diagnostics: List<KcDiagnostic>) {
        rounds.remove(check)?.let(::drop)
        rounds[check] = KeptRound(round, handle, diagnostics, reparsed)
        while (rounds.size > KEEP_ROUNDS) {
            val first = rounds.keys.first()
            drop(rounds.remove(first)!!)
        }
    }

    private fun drop(k: KeptRound) {
        k.round.token.invalidation = "dropped from the kept rounds"
        KcOps.close(k.handle)
    }

    override fun dispose() {
        rounds.values.forEach(::drop)
        rounds.clear()
        Disposer.dispose(disposable)
    }

    internal companion object {
        /** The Java PSI registry keys the core environment lacks, with the IDE's defaults. */
        private val javaRegistryKeys = mapOf(
            "javac.fresh.variables.for.captured.wildcards.only" to "true",
            "javac.unchecked.subtyping.during.incorporation" to "true",
            "unsound.capture.conversion.java.spec.change" to "false",
            "JDK8042508.bug.fixed" to "false",
            "java.empty.enum.constructor.ref" to "true",
            "java.correct.class.type.by.place.resolve.scope" to "true",
        )

        /** A KSP run's rounds that check different sources: the first, and the ones with generated files. */
        private const val KEEP_ROUNDS = 3

        /**
         * Registers what the application lacks, once: the environments of a
         * process share it, and sessions open concurrently (a Gradle build's
         * detekt tasks, in one class loader), so each part is looked for and
         * registered under one lock. Two that looked at once both found it
         * missing, and the second's registration failed ("Key ... duplicated").
         */
        @Synchronized
        fun registerApplicationParts() {
            // As KSP's standalone backend registers it: PluginException.createByClass
            // needs one.
            val app = ApplicationManager.getApplication()
            if (app.getService(PluginProblemReporter::class.java) == null) {
                app.javaClass.getMethod("registerService", Class::class.java, Any::class.java)
                    .invoke(app, PluginProblemReporter::class.java, KcPluginProblemReporter)
            }
            // What Java PSI's type inference needs and the core environment
            // lacks. KSP checks the Java sources after a processor's error,
            // which resolves their calls: one that takes a reference to a
            // method with checked exceptions asks this extension point for
            // handlers, and inference reads registry keys the IDE's Java
            // plugin declares, with these defaults (intellij.java.psi.impl.xml).
            // The registry reads a key's system property before its own values.
            if (!app.extensionArea.hasExtensionPoint(CustomExceptionHandler.KEY)) {
                CoreApplicationEnvironment.registerApplicationExtensionPoint(CustomExceptionHandler.KEY, CustomExceptionHandler::class.java)
            }
            for ((key, value) in javaRegistryKeys) {
                if (System.getProperty(key) == null) System.setProperty(key, value)
            }
        }
    }
}

/**
 * The environments of a process, by configuration: the class path (each
 * jar's size and modification time too), the JDK, the Java source roots
 * and the Java sources in them. Java PSI resolves against the Java file
 * manager's index of the roots, which is built once, so a change to the
 * Java sources makes a new environment; a Kotlin source's change only
 * reparses that file. The two environments no session uses that were used
 * last are kept.
 *
 * With the environment variable KC_KSP_FORGET set, a run keeps nothing for
 * the next: no environment here, and no class path in libkc. A daemon then
 * holds no module's files, models and class path between its builds, and
 * every run parses and reads them again.
 */
internal object KcEnvironments {
    private const val KEEP = 2
    private val idle = ArrayList<KcEnvironment>() // least recently used first
    private val enabled = System.getProperty("kc.keepEnvironment") != "false"

    /** Read for each run: a daemon's builds can differ in their environment variables. */
    private val forget get() = System.getenv("KC_KSP_FORGET") != null

    @Synchronized
    fun acquire(config: KcModuleConfig, javaSources: List<String>): KcEnvironment {
        val key = key(config, javaSources)
        if (enabled && !forget) {
            val i = idle.indexOfLast { it.key == key }
            if (i >= 0) return idle.removeAt(i)
        }
        return KcEnvironment(key, config)
    }

    @Synchronized
    fun release(e: KcEnvironment) {
        e.provider.clear()
        e.kotlinClasses.find(null)
        if (forget) {
            e.dispose()
            idle.forEach { it.dispose() }
            idle.clear()
            KcOps.trim()
            KcTimer().print("environments forgotten")
            return
        }
        if (!enabled) {
            e.dispose()
            return
        }
        idle += e
        while (idle.size > KEEP) idle.removeAt(0).dispose()
    }

    private fun key(config: KcModuleConfig, javaSources: List<String>): String {
        fun stamp(f: File) = "${f.path}:${f.length()}:${f.lastModified()}"
        return buildString {
            (config.libraries + config.friends).distinct().forEach { append(stamp(it)).append('\n') }
            config.jdkHome?.let { append(stamp(File(it, "lib/modules"))).append('\n') }
            config.allSourceRoots.forEach { append("root=").append(it.path).append('\n') }
            javaSources.forEach { append(stamp(File(it))).append('\n') }
        }
    }
}

/** Reports a plugin's problem as a [PluginException] of no plugin, as KSP's standalone backend does. */
private object KcPluginProblemReporter : PluginProblemReporter {
    override fun createPluginExceptionByClass(errorMessage: String, cause: Throwable?, pluginClass: Class<*>) =
        PluginException(errorMessage, cause, null)
}

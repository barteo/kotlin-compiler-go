package io.github.barteo.kc.aa

import com.intellij.openapi.Disposable
import com.intellij.openapi.project.Project
import com.intellij.openapi.util.Disposer
import com.intellij.openapi.vfs.StandardFileSystems
import com.intellij.openapi.vfs.VirtualFileManager
import com.intellij.psi.PsiJavaFile
import org.jetbrains.kotlin.analysis.api.KaSession
import org.jetbrains.kotlin.config.AnalysisFlags
import org.jetbrains.kotlin.psi.KtFile
import java.io.File
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CompletionException
import java.util.concurrent.Executors

/**
 * kc's Analysis API for a client other than KSP: a linter that analyzes
 * one module's Kotlin sources once.
 * Its session answers what kc resolved in the code too ([KcLint]), and a
 * member kc doesn't answer returns an empty value while the session is
 * open ([KcMissing.lenient]).
 * Nothing here needs KSP on the class path.
 */
object KcStandalone {
    /**
     * Whether kc's check starts as early as it can (`-Dkc.prestart`, default
     * true): when the linter calls [prestart], or else before the session
     * builds its environment.
     */
    private val prestart = System.getProperty("kc.prestart") != "false"

    /** The check [prestart] started, until a session takes it. */
    private var early: Check? = null

    /**
     * Starts kc's check of [config]'s module before the session is opened,
     * as soon as a linter knows its sources, class path and options, such
     * as before it reads its own configuration and builds its compiler
     * configuration. [open] takes it over if it gets the same
     * module; otherwise it is closed when it ends.
     */
    @JvmStatic
    fun prestart(config: KcModuleConfig) {
        if (!prestart) return
        val c = Check(config)
        synchronized(this) {
            if (early != null) return
            early = c
        }
        c.start()
    }

    /** The check of [config]'s module: [prestart]'s if it checks the same, else a new one, not started. */
    private fun take(config: KcModuleConfig): Check {
        val key = Check.Key.of(config)
        val e = synchronized(this) { early.also { early = null } }
        if (e != null) {
            if (e.key == key) {
                KcMissing.log("took over the check started early")
                return e
            }
            KcMissing.log("the check started early checks another module (${e.key.differences(key).joinToString()}): checking again")
            e.closeWhenDone()
        }
        return Check(config, key)
    }

    /**
     * Opens a session over [config]'s module, which lasts until
     * [disposable] is disposed. kc starts analyzing the sources right
     * away, in the background; the first `analyze` call waits for it.
     */
    @JvmStatic
    fun open(disposable: Disposable, config: KcModuleConfig): Session {
        return Session(disposable, config, null, null)
    }

    /**
     * Opens a session over [config]'s module in [project], an IntelliJ
     * project the client built and owns, rather than in one kc builds:
     * JetBrains' standalone session builder's, for kc-aa-standalone. kc
     * registers its `KaSessionProvider` and reference providers in the
     * project, and the session's files are [files], the client's PSI of
     * the module's Kotlin sources, so that an `analyze` call on any of them
     * answers. The session lasts until [disposable] is disposed; the
     * project stays the client's.
     */
    @JvmStatic
    fun attach(disposable: Disposable, project: Project, config: KcModuleConfig, files: () -> List<KtFile>): Session {
        return Session(disposable, config, KcAttachedProject(project), files)
    }

    /** How far kc's types go in a file ([Session.fileStatus]). */
    enum class FileStatus {
        /** The file has no errors, and kc resolved all of it. */
        COMPLETE,

        /**
         * kc found errors in the file: the types are those of what it
         * resolved despite them. What it couldn't resolve has an error
         * type or no symbol, as under FIR.
         */
        PARTIAL,

        /**
         * The file has no types: it has a syntax error, uses a feature kc
         * doesn't support, or its PSI differs from kc's tree.
         */
        NONE,
    }

    /** A module's session: its IntelliJ project, its files and kc's analysis of them. */
    class Session internal constructor(
        disposable: Disposable,
        private val config: KcModuleConfig,
        host: KcHost?,
        private val files: (() -> List<KtFile>)?,
    ) {
        private val start = System.nanoTime()

        /** Set by [close], which runs once. */
        private val closed = java.util.concurrent.atomic.AtomicBoolean()

        init {
            // Lenient until [close]; registered first, so that a session
            // whose construction fails still ends it when disposed.
            KcMissing.beginLenient()
            Disposer.register(disposable, Disposable { close() })
        }

        /**
         * kc's check of the module, which reads the sources from their
         * paths and needs no PSI: [prestart]'s, or started before anything
         * else, so that it runs while the session builds its IntelliJ
         * environment (`KotlinCoreEnvironment` and the class path's index)
         * and then the linter's own setup. `-Dkc.prestart=false` starts it
         * after the environment, as before.
         */
        private val check = take(config)

        init {
            if (prestart) check.start()
        }

        private val environment: KcHost = host ?: KcEnvironment("standalone", config, kcTrees = true)

        val project: Project get() = environment.project

        // MockProject.registerService, called reflectively: kotlinc can't see
        // MockProject's supertypes in kotlin-compiler's IntelliJ core.
        fun <T : Any> registerProjectService(serviceInterface: Class<T>, serviceImplementation: T) {
            project.javaClass.getMethod("registerService", Class::class.java, Any::class.java)
                .invoke(project, serviceInterface, serviceImplementation)
        }

        fun <T : Any> registerProjectService(serviceImplementation: Class<T>) {
            project.javaClass.getMethod("registerService", Class::class.java).invoke(project, serviceImplementation)
        }

        /** The module's Kotlin files, scripts too, by path. */
        val ktFiles: List<KtFile> by lazy {
            files?.let { return@lazy it().distinct().sortedBy { f -> f.virtualFile?.path.orEmpty() } }
            val fs = VirtualFileManager.getInstance().getFileSystem(StandardFileSystems.FILE_PROTOCOL)
            config.sourceRoots.asSequence()
                .flatMap { root -> root.walkTopDown().filter { it.isFile && (it.extension == "kt" || it.extension == "kts") } }
                .map { it.absoluteFile.normalize() }
                .distinct()
                .sortedBy { it.path }
                .mapNotNull { f -> fs.refreshAndFindFileByPath(f.path)?.let(environment::psiFile) as? KtFile }
                .toList()
        }

        /**
         * kc's analysis of the module: the check, from the moment the
         * session is opened, while a small pool parses the PSI for the
         * round's index of it. As soon as kc's check is done, the pool
         * decodes each file's facts, off the threads that run the rules.
         */
        private val analysis = CompletableFuture<KaSession>()

        /** Whether the thread that completes [analysis] was started. */
        @Volatile
        private var analyzing = false

        // What the analysis found, set before it completes: declared ahead
        // of the init block that starts it.
        @Volatile private var lint: KcLint? = null
        @Volatile private var errors: List<KcDiagnostic> = emptyList()

        init {
            registerProjectService(org.jetbrains.kotlin.psi.KotlinReferenceProvidersService::class.java, KcReferenceProviders)
            environment.provider.lazySession = lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
                val waitStart = System.nanoTime()
                try {
                    analysis.join()
                } catch (e: CompletionException) {
                    throw e.cause ?: e
                } finally {
                    KcStats.time("the first analyze call waited for kc's analysis", System.nanoTime() - waitStart)
                }
            }
            if (!prestart) check.start()
            analyzing = true
            Thread(null, {
                try {
                    analysis.complete(analyze())
                } catch (e: Throwable) {
                    analysis.completeExceptionally(e)
                }
            }, "kc-analysis", 16L shl 20).apply { isDaemon = true }.start()
        }

        /** Waits for kc's analysis of the module, rethrowing its failure. */
        private fun analyzed() {
            try {
                analysis.join()
            } catch (e: CompletionException) {
                throw e.cause ?: e
            }
        }

        /**
         * The errors kc found in the module's sources, once it has analyzed
         * them, as `path:line:column: message`; the notes of features kc
         * doesn't support are marked `unsupported: feature:`.
         */
        val diagnostics: List<String>
            get() {
                analyzed()
                return errors.map { it.toString() }
            }

        /**
         * How far kc's types go in [file], one of the session's files, once
         * kc has analyzed the module. A linter may skip the rules that need
         * types in a file whose status is [FileStatus.NONE], where they would
         * see no references at all.
         */
        fun fileStatus(file: KtFile): FileStatus {
            analyzed()
            return when (lint?.status(file)) {
                KcFileFacts.COMPLETE -> FileStatus.COMPLETE
                KcFileFacts.PARTIAL -> FileStatus.PARTIAL
                else -> FileStatus.NONE
            }
        }

        /** kc's analysis of the module: its model, the round of it and the facts of its code. */
        private fun analyze(): KaSession {
            val t = KcTimer()
            val pool = Executors.newFixedThreadPool(Runtime.getRuntime().availableProcessors().coerceIn(1, 4)) { r ->
                Thread(null, r, "kc-pool", 16L shl 20).apply { isDaemon = true }
            }
            try {
                // The PSI, every file's tree parsed, on the pool: kc checks
                // the sources from disk meanwhile. kc takes the Kotlin files,
                // not scripts. A script is told by its extension: KtFile.isScript
                // builds the file's stubs, which parses it a second time, and
                // makes its PSI switch from the stubs to the tree later.
                val parsed = CompletableFuture.supplyAsync({ ktFiles.filter { it.virtualFile != null && it.virtualFile.extension == "kt" } }, pool)
                    .thenCompose { files ->
                        CompletableFuture.allOf(*files.map { f -> CompletableFuture.runAsync({ KcRound.preorder(f.node) }, pool) }.toTypedArray())
                            .thenApply { files }
                    }
                val m = check.join()
                val model = m.handle
                t.mark("check")
                val errors = m.diagnostics
                // Errors don't stop the facts: a file with errors has those
                // of what kc resolved despite them, and only one with a
                // syntax error or a feature kc doesn't support has none.
                val facts = m.files.mapIndexed { i, f -> CompletableFuture.supplyAsync({ KcOps.facts(m.handle, i, f.nodes) }, pool) }
                if (errors.isNotEmpty()) {
                    val inFiles = errors.mapNotNull { it.path.ifEmpty { null } }.distinct().size
                    System.err.println("kc: kc found ${errors.size} errors in $inFiles files; the type-resolution rules see what kc resolved despite them:")
                    errors.take(10).forEach { System.err.println("kc:   $it") }
                }
                val files = parsed.join()
                t.mark("psi")
                val byPath = files.associateBy { File(it.virtualFile.path).canonicalPath }
                val joined = m.files.map { f -> f to (byPath[f.path] ?: error("kc: no PSI for ${f.path}")) }
                val fs = VirtualFileManager.getInstance().getFileSystem(StandardFileSystems.FILE_PROTOCOL)
                val java = check.key.paths.filter { it.endsWith(".java") }.mapNotNull { p ->
                    fs.refreshAndFindFileByPath(p)?.let { environment.psiFile(it) as? PsiJavaFile }
                }
                val round = KcRound(joined, { id -> KcOps.cls(model, id) }, { fq -> KcOps.pkg(model, fq) }, java, project, errors)
                val lint = KcLint(round, joined, facts)
                this.lint = lint
                this.errors = errors
                t.mark("round")
                t.print("standalone files=${files.size}")
                KcMissing.log("analyzed ${files.size} files in ${(System.nanoTime() - start) / 1_000_000} ms")
                return KcAnalysis.session(
                    KcAnalysis(
                        round, KcModule(project, config), KcLibraryModule(project, config), lint,
                        config.fragments.takeIf { it.isNotEmpty() }?.let(::KcFragments),
                    ),
                )
            } finally {
                // Every task is submitted by now: the pool ends with them.
                pool.shutdown()
            }
        }

        private fun close() {
            if (!closed.compareAndSet(false, true)) return
            // Each step on its own: a session whose construction failed
            // has only some of what they release.
            try {
                // The analysis owns the handles until it ends.
                if (analyzing) runCatching { analysis.join() }
                runCatching { environment.provider.clear() }
                runCatching { check.close() }
                runCatching { environment.dispose() }
            } finally {
                KcMissing.endLenient()
            }
        }
    }

    /**
     * kc's check of a module's sources, from their paths, on a thread of
     * its own: the model and the facts of its code. It owns the model's and
     * the session's handles until [close].
     */
    internal class Check(private val config: KcModuleConfig, val key: Key = Key.of(config)) {
        /** What the check reads: two checks with the same key check the same. */
        data class Key(
            val paths: List<String>,
            val jdkHome: String?,
            val moduleName: String,
            val classPath: List<String>,
            val friendPaths: List<String>,
            val optIns: List<String>,
            val jvmTarget: String?,
            val explicitApi: String?,
            val fragments: List<Triple<String, List<String>, List<String>>>,
        ) {
            /** The names of the fields that differ from [other]'s. */
            fun differences(other: Key): List<String> = listOfNotNull(
                "paths".takeIf { paths != other.paths },
                "jdkHome".takeIf { jdkHome != other.jdkHome },
                "moduleName".takeIf { moduleName != other.moduleName },
                "classPath".takeIf { classPath != other.classPath },
                "friendPaths".takeIf { friendPaths != other.friendPaths },
                "optIns".takeIf { optIns != other.optIns },
                "jvmTarget($jvmTarget, ${other.jvmTarget})".takeIf { jvmTarget != other.jvmTarget },
                "explicitApi($explicitApi, ${other.explicitApi})".takeIf { explicitApi != other.explicitApi },
                "fragments".takeIf { fragments != other.fragments },
            )

            companion object {
                // The Kotlin sources and, as KSP's session passes them, the
                // Java sources of every root, which kc's check reads too:
                // without them, Kotlin code that uses the module's Java
                // classes doesn't compile, and the module has no facts.
                fun of(config: KcModuleConfig) = Key(
                    paths = (sources(config.sourceRoots, "kt") + sources(config.allSourceRoots, "java")).distinct().toList(),
                    jdkHome = config.jdkHome?.path,
                    moduleName = config.moduleName,
                    classPath = (config.libraries + config.friends).map { it.path }.distinct(),
                    friendPaths = config.friends.map { it.path },
                    optIns = config.optIns,
                    jvmTarget = config.jvmTarget,
                    // The language version settings' explicit API mode, as
                    // kotlinc's -Xexplicit-api sets it: disable, warning or strict.
                    explicitApi = config.languageVersionSettings.getFlag(AnalysisFlags.explicitApiMode).state,
                    // Their roots as the sources' paths are: canonical.
                    fragments = config.fragments.map { f -> Triple(f.name, f.roots.map { it.canonicalPath }, f.refines) },
                )

                private fun sources(roots: List<File>, extension: String): List<String> = roots.asSequence()
                    .flatMap { root -> root.walkTopDown().filter { it.isFile && it.extension == extension } }
                    .map { it.canonicalPath }
                    .distinct()
                    .sorted()
                    .toList()
            }
        }

        private val result = CompletableFuture<KcModel>()
        private val started = java.util.concurrent.atomic.AtomicBoolean()
        @Volatile private var handle = 0L

        fun start() {
            if (!started.compareAndSet(false, true)) return
            // A big stack: Go's runtime runs its calls on this thread's.
            Thread(null, {
                try {
                    result.complete(run())
                } catch (e: Throwable) {
                    result.completeExceptionally(e)
                }
            }, "kc-check", 64L shl 20).apply { isDaemon = true }.start()
        }

        /** The model, once the check is done. */
        fun join(): KcModel = try {
            result.join()
        } catch (e: CompletionException) {
            throw e.cause ?: e
        }

        private fun run(): KcModel {
            val t = KcTimer()
            if (KcMissing.trace) {
                // The JVM's own start time, in ms: the process's start instant
                // is in whole seconds of the boot time on Linux, up to 1 s off.
                val jvmStart = java.lang.management.ManagementFactory.getRuntimeMXBean().startTime
                KcStats.time("from the JVM's start to kc's check", (System.currentTimeMillis() - jvmStart) * 1_000_000)
            }
            handle = KcOps.open(
                KcOps.Config(
                    jdkHome = key.jdkHome,
                    noJdk = false,
                    moduleName = key.moduleName,
                    jobs = Runtime.getRuntime().availableProcessors(),
                    classPath = key.classPath,
                    friendPaths = key.friendPaths,
                    facts = true,
                    optIns = key.optIns,
                    jvmTarget = key.jvmTarget,
                    explicitApi = key.explicitApi,
                    fragments = key.fragments,
                ),
            )
            t.mark("open")
            val m = KcOps.update(handle, key.paths)
            t.mark("update")
            t.print("check")
            return m
        }

        /** Closes the model and the session, once the check has ended. */
        fun close() {
            if (!started.get()) return
            val m = runCatching { result.join() }.getOrNull()
            if (m != null && m.handle != 0L) KcOps.close(m.handle)
            if (handle != 0L) KcOps.close(handle)
        }

        /** [close], on a thread of its own: for a check no session takes. */
        fun closeWhenDone() {
            Thread({ close() }, "kc-check-close").apply { isDaemon = true }.start()
        }
    }
}

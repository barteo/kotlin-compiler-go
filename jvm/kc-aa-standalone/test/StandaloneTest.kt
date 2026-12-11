// The test of kc-aa-standalone (jvm/kc-aa-standalone/build.sh test): a tool built on JetBrains'
// standalone session builder, compiled against JetBrains' surface jars as detekt is, which runs
// on kc when its class path has kc's jars in place of JetBrains' implementation jars.
//
//	StandaloneTestKt SRC_DIR JDK_HOME LIBRARY_JAR STDLIB_JAR
//
// It builds its session as detekt-core's EnvironmentAware does (a JDK module, a library module,
// a friend module and a source module), then checks what analyze {} says about SRC_DIR's files:
// expression types, calls to a JDK and a library symbol, and diagnostics. It fails with the
// list of what didn't match.
import com.intellij.openapi.util.Disposer
import com.intellij.pom.PomModel
import com.intellij.pom.tree.TreeAspect
import org.jetbrains.kotlin.analysis.api.analyze
import org.jetbrains.kotlin.analysis.api.components.KaDiagnosticCheckerFilter
import org.jetbrains.kotlin.analysis.api.resolution.successfulFunctionCallOrNull
import org.jetbrains.kotlin.analysis.api.resolution.symbol
import org.jetbrains.kotlin.analysis.api.session.KaSessionProvider
import org.jetbrains.kotlin.analysis.api.standalone.buildStandaloneAnalysisAPISession
import org.jetbrains.kotlin.analysis.api.types.KaClassType
import org.jetbrains.kotlin.analysis.project.structure.builder.buildKtLibraryModule
import org.jetbrains.kotlin.analysis.project.structure.builder.buildKtSdkModule
import org.jetbrains.kotlin.analysis.project.structure.builder.buildKtSourceModule
import org.jetbrains.kotlin.config.ApiVersion
import org.jetbrains.kotlin.config.JvmTarget
import org.jetbrains.kotlin.config.KotlinCompilerVersion
import org.jetbrains.kotlin.config.LanguageVersion
import org.jetbrains.kotlin.config.LanguageVersionSettingsImpl
import org.jetbrains.kotlin.platform.jvm.JvmPlatforms
import org.jetbrains.kotlin.psi.KtCallExpression
import org.jetbrains.kotlin.psi.KtDotQualifiedExpression
import org.jetbrains.kotlin.psi.KtFile
import org.jetbrains.kotlin.psi.KtNamedFunction
import org.jetbrains.kotlin.psi.psiUtil.collectDescendantsOfType
import java.io.File
import java.lang.reflect.Proxy
import kotlin.io.path.Path
import kotlin.system.exitProcess

/**
 * detekt's DetektPomModel: a project service detekt registers before it builds its modules. A
 * proxy, as PomModel's members differ between the IntelliJ core of kotlin-compiler and that of
 * JetBrains' IntelliJ API jar, and a build tool may compile against either first.
 */
private fun testPomModel(): PomModel =
    Proxy.newProxyInstance(PomModel::class.java.classLoader, arrayOf(PomModel::class.java)) { _, _, _ -> null } as PomModel

private val failures = mutableListOf<String>()

private fun expect(what: String, actual: Any?, wanted: Any?) {
    val ok = actual == wanted
    println("${if (ok) "ok  " else "FAIL"} $what: $actual" + if (ok) "" else " (wanted $wanted)")
    if (!ok) failures += what
}

fun main(args: Array<String>) {
    val (srcDir, jdkHome, libraryJar, stdlibJar) = args

    // detekt reads the compiler's version; kotlin-compiler 2.5.0, which kc-aa brings, has it.
    expect("KotlinCompilerVersion.VERSION", KotlinCompilerVersion.VERSION, "2.5.0")
    // None of JetBrains' implementation jars is on the class path.
    for (c in listOf(
        "org.jetbrains.kotlin.analysis.api.fir.KaFirSession", // kotlin-analysis-api-implementation
        "org.jetbrains.kotlin.analysis.low.level.api.fir.api.LLResolutionFacade",
        "org.jetbrains.kotlin.analysis.api.standalone.base.declarations.KotlinStandaloneIndexCache", // standalone-implementation
        "org.jetbrains.kotlin.analysis.api.fir.diagnostics.KaFirDiagnostic", // fir-diagnostics
    )) {
        expect("no class $c", runCatching { Class.forName(c) }.isFailure, true)
    }
    // JetBrains' platform interface jar stays: it has no implementation, and kc-aa implements it.
    val jars = System.getProperty("java.class.path").split(File.pathSeparator).map { File(it).name }
    for (removed in listOf("kotlin-analysis-api-implementation", "kotlin-analysis-api-standalone-implementation",
        "kotlin-analysis-api-intellij-implementation-components", "kotlin-analysis-api-fir-diagnostics")) {
        expect("no $removed jar", jars.none { it.startsWith("$removed-") }, true)
    }
    expect("JetBrains' platform interface jar", jars.any { it.startsWith("kotlin-analysis-api-platform-interface-2.5.0") }, true)
    // kc's copy of the Analysis API is gone: every class of it is JetBrains'.
    expect("no kc-aa-api jar", jars.none { it.startsWith("kc-aa-api") }, true)

    val disposable = Disposer.newDisposable("StandaloneTest")
    val platform = JvmPlatforms.jvmPlatformByTargetVersion(JvmTarget.JVM_17)
    val session = buildStandaloneAnalysisAPISession(disposable) {
        registerProjectService(TreeAspect::class.java)
        registerProjectService(PomModel::class.java, testPomModel())
        buildKtModuleProvider {
            this.platform = platform
            val jdk = buildKtSdkModule {
                addBinaryRootsFromJdkHome(Path(jdkHome), isJre = false)
                this.platform = platform
                libraryName = "jdk"
            }
            val classpath = buildKtLibraryModule {
                this.platform = platform
                addBinaryRoot(Path(libraryJar))
                addBinaryRoot(Path(stdlibJar))
                libraryName = "classpath"
            }
            val friends = buildKtLibraryModule {
                this.platform = platform
                addBinaryRoot(Path(libraryJar))
                libraryName = "friends"
            }
            addModule(buildKtSourceModule {
                addSourceRoots(listOf(Path(srcDir)))
                this.platform = platform
                moduleName = "fixture"
                languageVersionSettings = LanguageVersionSettingsImpl(LanguageVersion.KOTLIN_2_5, ApiVersion.KOTLIN_2_5)
                addRegularDependency(jdk)
                addRegularDependency(classpath)
                addFriendDependency(friends)
            })
        }
    }

    val modules = session.modulesWithFiles
    expect("source modules", modules.keys.map { it.name }, listOf("fixture"))
    val files = modules.values.single().filterIsInstance<KtFile>().associateBy { it.name }
    expect("files", files.keys.sorted(), listOf("Calls.kt", "Errors.kt"))
    expect("KaSessionProvider", KaSessionProvider.getInstance(session.project).javaClass.simpleName, "KcSessionProvider")

    val calls = files.getValue("Calls.kt")
    val functions = calls.declarations.filterIsInstance<KtNamedFunction>().associateBy { it.name }
    analyze(calls) {
        // Expression types.
        val doubled = functions.getValue("doubled").bodyExpression!!.expressionType as? KaClassType
        expect("doubled()'s type", doubled?.classId?.asString(), "kotlin/collections/List")
        expect("doubled()'s type argument", (doubled?.typeArguments?.singleOrNull()?.type as? KaClassType)?.classId?.asString(), "kotlin/Int")
        val length = functions.getValue("length").bodyExpression!!.expressionType as? KaClassType
        expect("length()'s type", length?.classId?.asString(), "kotlin/Int")
        expect("length()'s type is nullable", length?.isMarkedNullable, false)

        // A call of the JDK.
        val now = functions.getValue("now").bodyExpression!!.collectDescendantsOfType<KtCallExpression>().single()
        expect("System.currentTimeMillis() resolves to",
            now.resolveToCall()?.successfulFunctionCallOrNull()?.symbol?.callableId?.toString(), "java/lang/System.currentTimeMillis")
        expect("System.currentTimeMillis()'s type", (now.expressionType as? KaClassType)?.classId?.asString(), "kotlin/Long")

        // Calls of the library: its constructor and a member.
        val greet = functions.getValue("greeting").bodyExpression as KtDotQualifiedExpression
        expect("Greeter(\"kc\") resolves to a constructor of",
            (greet.receiverExpression.resolveToCall()?.successfulFunctionCallOrNull()?.symbol?.returnType as? KaClassType)?.classId?.asString(),
            "fixture/lib/Greeter")
        expect("greet() resolves to",
            greet.selectorExpression!!.resolveToCall()?.successfulFunctionCallOrNull()?.symbol?.callableId?.toString(), "fixture/lib/Greeter.greet")
        // An internal function of a friend module.
        val secret = functions.getValue("friendly").bodyExpression!!
        expect("secret() resolves to",
            secret.resolveToCall()?.successfulFunctionCallOrNull()?.symbol?.callableId?.toString(), "fixture/lib/secret")

        expect("Calls.kt's diagnostics", calls.collectDiagnostics(KaDiagnosticCheckerFilter.ONLY_COMMON_CHECKERS).map { it.factoryName }, emptyList<String>())
    }

    val errors = files.getValue("Errors.kt")
    analyze(errors) {
        val diagnostics = errors.collectDiagnostics(KaDiagnosticCheckerFilter.ONLY_COMMON_CHECKERS)
        for (d in diagnostics) println("     ${d.factoryName} at ${d.psi.text}: ${d.defaultMessage}")
        expect("Errors.kt has a type mismatch", diagnostics.any { it.defaultMessage.contains("type mismatch") }, true)
        expect("Errors.kt has an error on missingFunction", diagnostics.any { it.psi.text.contains("missingFunction") }, true)
    }

    Disposer.dispose(disposable)
    if (failures.isNotEmpty()) {
        println("${failures.size} failed: ${failures.joinToString()}")
        exitProcess(1)
    }
    println("all passed")
    // kc's threads are daemons; the IntelliJ application's executors may not be.
    exitProcess(0)
}

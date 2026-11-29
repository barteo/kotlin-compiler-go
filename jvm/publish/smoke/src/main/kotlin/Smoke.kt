// Smoke test of kc's published artifacts: opens a KcStandalone session over a module's Kotlin
// sources, as detekt does, and prints, for each file, its declarations and how many of its
// calls the Analysis API resolves. The library comes from the libkc natives jar on the class
// path: no -Dkc.lib, no LD_PRELOAD.
//
//   Smoke <source root> <jdk home> <library>...
//
// Exits non-zero if the session finds no declarations or resolves no call.

import com.intellij.openapi.util.Disposer
import io.github.barteo.kc.aa.KcModuleConfig
import io.github.barteo.kc.aa.KcStandalone
import org.jetbrains.kotlin.analysis.api.analyze
import org.jetbrains.kotlin.analysis.api.resolution.successfulFunctionCallOrNull
import org.jetbrains.kotlin.psi.KtCallExpression
import org.jetbrains.kotlin.psi.KtNamedDeclaration
import org.jetbrains.kotlin.psi.psiUtil.collectDescendantsOfType
import java.io.File
import kotlin.system.exitProcess

fun main(args: Array<String>) {
    val (declarations, calls) = smoke(args)
    if (declarations == 0 || calls == 0) {
        println("FAIL: $declarations declarations, $calls calls resolved")
        exitProcess(1)
    }
}

/**
 * Runs the test and returns the number of declarations and of resolved calls: an IntArray, a
 * JDK type, since the Gradle worker that calls it has another kotlin.Pair.
 */
fun smoke(args: Array<String>): IntArray {
    val root = File(args[0])
    val config = KcModuleConfig(
        moduleName = "smoke",
        sourceRoots = listOf(root),
        libraries = args.drop(2).map(::File),
        jdkHome = File(args[1]),
        jvmTarget = "17",
    )
    val disposable = Disposer.newDisposable("smoke")
    var declarations = 0
    var resolved = 0
    try {
        val session = KcStandalone.open(disposable, config)
        for (file in session.ktFiles) {
            analyze(file) {
                val decls = file.collectDescendantsOfType<KtNamedDeclaration>().filter { it.name != null }
                val withSymbols = decls.count { runCatching { it.symbol }.isSuccess }
                val callExprs = file.collectDescendantsOfType<KtCallExpression>()
                val ok = callExprs.count { runCatching { it.resolveToCall()?.successfulFunctionCallOrNull() }.getOrNull() != null }
                println("${File(file.virtualFile.path).relativeTo(root)}: ${decls.size} declarations ($withSymbols with symbols), $ok of ${callExprs.size} calls resolved")
                declarations += withSymbols
                resolved += ok
            }
        }
    } finally {
        Disposer.dispose(disposable)
    }
    println("kc-aa ${KcStandalone::class.java.`package`.implementationVersion}: $declarations declarations, $resolved calls resolved")
    return intArrayOf(declarations, resolved)
}

// Smoke test of kc's published artifacts: opens a KcStandalone session over a module's Kotlin
// sources, as detekt does, and prints, for each file, its declarations and how many of its
// calls the Analysis API resolves (smokeConcurrently: three sessions at once). The library comes from the libkc natives jar on the class
// path: no -Dkc.lib, no LD_PRELOAD.
//
//   Smoke <source root> <jdk home> <library>...
//
// Exits non-zero if the session finds no declarations or resolves no call, or if a file's text,
// read once the session is disposed (as detekt's tests read a finding's file), isn't its source.

import com.intellij.openapi.util.Disposer
import io.github.barteo.kc.aa.KcModuleConfig
import io.github.barteo.kc.aa.KcStandalone
import org.jetbrains.kotlin.analysis.api.analyze
import org.jetbrains.kotlin.analysis.api.resolution.successfulFunctionCallOrNull
import org.jetbrains.kotlin.psi.KtCallExpression
import org.jetbrains.kotlin.psi.KtFile
import org.jetbrains.kotlin.psi.KtNamedDeclaration
import org.jetbrains.kotlin.psi.psiUtil.collectDescendantsOfType
import java.io.File
import java.util.concurrent.CyclicBarrier
import java.util.concurrent.TimeUnit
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
    var files = emptyList<KtFile>()
    try {
        val session = KcStandalone.open(disposable, config)
        files = session.ktFiles
        for (file in files) {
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
    for (file in files) {
        // IntelliJ loads a file with its line separators converted to "\n".
        val source = File(file.virtualFile.path).readText().replace("\r\n", "\n").replace('\r', '\n')
        check(file.text == source) { "${file.virtualFile.path}: its text read after the session differs from its source" }
    }
    println("kc-aa ${KcStandalone::class.java.`package`.implementationVersion}: $declarations declarations, $resolved calls resolved")
    return intArrayOf(declarations, resolved)
}

/**
 * Runs [smoke] on three threads at once, as a Gradle build's detekt tasks open their sessions
 * in one class loader: the first sessions of a class loader register what its IntelliJ
 * application lacks, each finding it missing if they look at the same time. Returns the
 * totals; throws the first thread's failure.
 */
fun smokeConcurrently(args: Array<String>): IntArray {
    val n = 3
    val barrier = CyclicBarrier(n)
    val results = arrayOfNulls<IntArray>(n)
    val failures = java.util.Collections.synchronizedList(ArrayList<Throwable>())
    // 8 MB stacks, as the run task gives the main thread.
    val threads = (0 until n).map { i ->
        Thread(null, {
            try {
                barrier.await(5, TimeUnit.MINUTES)
                results[i] = smoke(args)
            } catch (t: Throwable) {
                failures += t
            }
        }, "smoke-$i", 8L shl 20)
    }
    threads.forEach(Thread::start)
    threads.forEach(Thread::join)
    failures.firstOrNull()?.let { throw it }
    return intArrayOf(results.sumOf { it!![0] }, results.sumOf { it!![1] })
}

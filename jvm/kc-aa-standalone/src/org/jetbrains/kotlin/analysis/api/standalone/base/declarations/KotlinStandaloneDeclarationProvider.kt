package org.jetbrains.kotlin.analysis.api.standalone.base.declarations

import com.intellij.core.CoreApplicationEnvironment
import com.intellij.openapi.project.Project
import com.intellij.openapi.vfs.VirtualFile
import com.intellij.psi.search.GlobalSearchScope
import org.jetbrains.kotlin.analysis.api.platform.declarations.KotlinCompositeDeclarationProvider
import org.jetbrains.kotlin.analysis.api.platform.declarations.KotlinDeclarationProvider
import org.jetbrains.kotlin.analysis.api.platform.declarations.KotlinDeclarationProviderFactory
import org.jetbrains.kotlin.analysis.api.platform.declarations.KotlinDeclarationProviderMerger
import org.jetbrains.kotlin.analysis.api.platform.declarations.KotlinFileBasedDeclarationProvider
import org.jetbrains.kotlin.analysis.api.projectStructure.KaModule
import org.jetbrains.kotlin.psi.KtFile

/**
 * kc-aa-standalone: the declarations of the session's Kotlin sources, by
 * file, for a client that asks the platform for them. kc's `KaSession`
 * doesn't: kc finds declarations itself, in the sources and the class
 * path. So this indexes no library, and has the constructor of JetBrains'
 * factory, whose builder calls it, but reads only the sources.
 */
class KotlinStandaloneDeclarationProviderFactory(
    @Suppress("unused") private val project: Project,
    @Suppress("unused") private val environment: CoreApplicationEnvironment,
    sourceKtFiles: Collection<KtFile>,
    @Suppress("unused") binaryRoots: List<VirtualFile> = emptyList(),
    @Suppress("unused") sharedBinaryRoots: List<VirtualFile> = emptyList(),
    @Suppress("unused") skipBuiltins: Boolean = false,
    @Suppress("unused") shouldBuildStubsForBinaryLibraries: Boolean = false,
    @Suppress("unused") private val shouldComputeBinaryLibraryPackageSets: Boolean = false,
    @Suppress("unused") postponeIndexing: Boolean = false,
) : KotlinDeclarationProviderFactory {
    private val files = sourceKtFiles.toList()

    override fun createDeclarationProvider(scope: GlobalSearchScope, contextualModule: KaModule?): KotlinDeclarationProvider =
        KotlinCompositeDeclarationProvider.create(
            files.filter { f -> f.virtualFile.let { it != null && scope.contains(it) } }.map(::KotlinFileBasedDeclarationProvider),
        )

    /** The Kotlin files JetBrains' index makes for library files: none, as it indexes no library. */
    fun getAdditionalCreatedKtFiles(): List<KtFile> = emptyList()
}

/** kc-aa-standalone: merges declaration providers into a composite one. */
class KotlinStandaloneDeclarationProviderMerger(@Suppress("unused") private val project: Project) : KotlinDeclarationProviderMerger {
    override fun merge(providers: List<KotlinDeclarationProvider>): KotlinDeclarationProvider =
        KotlinCompositeDeclarationProvider.create(providers)
}

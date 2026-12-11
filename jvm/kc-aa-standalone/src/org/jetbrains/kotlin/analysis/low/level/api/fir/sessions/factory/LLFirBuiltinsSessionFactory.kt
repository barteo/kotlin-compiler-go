package org.jetbrains.kotlin.analysis.low.level.api.fir.sessions.factory

import com.intellij.openapi.project.Project
import com.intellij.openapi.util.Key
import com.intellij.psi.search.GlobalSearchScope
import org.jetbrains.kotlin.analysis.api.KaExperimentalApi
import org.jetbrains.kotlin.analysis.api.projectStructure.KaBuiltinsModule
import org.jetbrains.kotlin.analysis.low.level.api.fir.sessions.LLFirBuiltinsAndCloneableSession
import org.jetbrains.kotlin.platform.TargetPlatform
import java.util.concurrent.ConcurrentHashMap

/**
 * kc-aa-standalone: the built-ins sessions of a project, one per platform.
 * JetBrains' standalone project structure provider asks it for the
 * built-ins module of its platform. kc reads the built-ins from the class
 * path, so the module has no files: a `.kotlin_builtins` file belongs to
 * the module of its library, as any other file of the class path.
 */
class LLFirBuiltinsSessionFactory(private val project: Project) {
    private val sessions = ConcurrentHashMap<TargetPlatform, LLFirBuiltinsAndCloneableSession>()

    fun getBuiltinsSession(platform: TargetPlatform): LLFirBuiltinsAndCloneableSession =
        sessions.getOrPut(platform) { LLFirBuiltinsAndCloneableSession(KcBuiltinsModule(platform, project)) }

    companion object {
        private val KEY = Key.create<LLFirBuiltinsSessionFactory>("kc.LLFirBuiltinsSessionFactory")

        fun getInstance(project: Project): LLFirBuiltinsSessionFactory = synchronized(project) {
            project.getUserData(KEY) ?: LLFirBuiltinsSessionFactory(project).also { project.putUserData(KEY, it) }
        }
    }
}

private class KcBuiltinsModule(override val targetPlatform: TargetPlatform, override val project: Project) : KaBuiltinsModule {
    override val baseContentScope: GlobalSearchScope get() = GlobalSearchScope.EMPTY_SCOPE
    override val contentScope: GlobalSearchScope get() = GlobalSearchScope.EMPTY_SCOPE

    @KaExperimentalApi
    override val moduleDescription: String get() = "Builtins for $targetPlatform"

    override fun equals(other: Any?) = other is KcBuiltinsModule && other.targetPlatform == targetPlatform && other.project == project
    override fun hashCode() = targetPlatform.hashCode()
}

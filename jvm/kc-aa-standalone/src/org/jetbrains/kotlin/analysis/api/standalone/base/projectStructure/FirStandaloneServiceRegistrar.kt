package org.jetbrains.kotlin.analysis.api.standalone.base.projectStructure

import com.intellij.core.CoreApplicationEnvironment
import com.intellij.diagnostic.PluginException
import com.intellij.diagnostic.PluginProblemReporter
import com.intellij.lang.LanguageExtensionPoint
import com.intellij.mock.MockApplication
import com.intellij.mock.MockProject
import com.intellij.openapi.Disposable
import com.intellij.psi.PsiElementFinder
import com.intellij.psi.impl.PsiElementFinderImpl
import io.github.barteo.kc.aa.standalone.KcStandaloneSessions
import org.jetbrains.kotlin.analysis.api.KaImplementationDetail
import org.jetbrains.kotlin.analysis.api.platform.KotlinMessageBusProvider
import org.jetbrains.kotlin.analysis.api.platform.KotlinProjectMessageBusProvider

/**
 * kc-aa-standalone: the services of a standalone session, which JetBrains'
 * session builder registers through this object (`FirStandaloneServiceRegistrar.INSTANCE`).
 * JetBrains' registers the FIR implementation of the Analysis API; this one
 * registers kc's: once the builder has registered the project's structure,
 * [registerProjectModelServices] opens kc's session over the project's source
 * module ([KcStandaloneSessions]), whose `KaSessionProvider` answers every
 * `analyze` call. The rest is what IntelliJ's core needs for Java PSI, as
 * JetBrains' registrar has it, without the FIR, light-class and decompiler
 * services, which kc doesn't use.
 */
@KaImplementationDetail
object FirStandaloneServiceRegistrar : AnalysisApiSimpleServiceRegistrar() {
    override fun registerApplicationServices(application: MockApplication, disposable: Disposable) {
        // CoreApplicationEnvironment doesn't have it.
        val languageStubDefinitionEpName = "com.intellij.languageStubDefinition"
        val extensionArea = application.extensionArea
        if (!extensionArea.hasExtensionPoint(languageStubDefinitionEpName)) {
            CoreApplicationEnvironment.registerExtensionPoint(extensionArea, languageStubDefinitionEpName, LanguageExtensionPoint::class.java)
        }
        // To report a stub builder's exceptions as JetBrains' registrar does.
        if (application.getService(PluginProblemReporter::class.java) == null) {
            application.registerService(
                PluginProblemReporter::class.java,
                PluginProblemReporter { errorMessage, cause, _ -> PluginException(errorMessage, cause, null) },
            )
        }
    }

    override fun registerProjectServices(project: MockProject) {
        // The message bus of the platform's modification events, which the
        // builder's package providers and modification trackers subscribe to,
        // as JetBrains' Analysis API registers it (analysis-api-impl-base.xml).
        project.registerService(KotlinMessageBusProvider::class.java, KotlinProjectMessageBusProvider::class.java)
    }

    override fun registerProjectModelServices(project: MockProject, disposable: Disposable) {
        // Java PSI's finder of the Java classes of the class path and the sources.
        PsiElementFinder.EP.getPoint(project).registerExtension(PsiElementFinderImpl(project), disposable)
        KcStandaloneSessions.attach(project, disposable)
    }
}

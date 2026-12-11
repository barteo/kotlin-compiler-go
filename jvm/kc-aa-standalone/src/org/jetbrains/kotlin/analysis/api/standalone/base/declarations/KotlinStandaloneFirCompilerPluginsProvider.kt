package org.jetbrains.kotlin.analysis.api.standalone.base.declarations

import org.jetbrains.kotlin.extensions.ExtensionPointDescriptor
import org.jetbrains.kotlin.analysis.api.platform.projectStructure.KotlinCompilerPluginsProvider
import org.jetbrains.kotlin.analysis.api.projectStructure.KaModule
import org.jetbrains.kotlin.config.CompilerConfiguration

/**
 * kc-aa-standalone: the compiler plugins of a session, which JetBrains'
 * builder registers from a compiler configuration (its hidden, deprecated
 * `registerCompilerPluginServices`). kc runs no compiler plugins, so there
 * are none.
 */
class KotlinStandaloneFirCompilerPluginsProvider(@Suppress("unused") compilerConfiguration: CompilerConfiguration) :
    KotlinCompilerPluginsProvider {
    override fun <T : Any> getRegisteredExtensions(module: KaModule, extensionType: ExtensionPointDescriptor<T>): List<T> = emptyList()

    override fun isPluginOfTypeRegistered(module: KaModule, pluginType: KotlinCompilerPluginsProvider.CompilerPluginType): Boolean = false
}

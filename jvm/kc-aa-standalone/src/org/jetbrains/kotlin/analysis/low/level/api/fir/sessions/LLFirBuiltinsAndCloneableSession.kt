package org.jetbrains.kotlin.analysis.low.level.api.fir.sessions

import org.jetbrains.kotlin.analysis.api.projectStructure.KaModule

/**
 * kc-aa-standalone: the built-ins session of a platform, of which JetBrains'
 * standalone project structure provider reads only the module, to tell
 * whether a `.kotlin_builtins` file belongs to it.
 */
class LLFirBuiltinsAndCloneableSession(val ktModule: KaModule)

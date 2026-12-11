package org.jetbrains.kotlin.analysis.api.fir.utils

/**
 * kc-aa-standalone: the name of the FIR cache cleaner's service, which
 * JetBrains' standalone session builder unregisters from the project when
 * the cache cleaner isn't enabled. kc has no FIR caches, so nothing
 * registers it.
 */
interface KaFirCacheCleaner

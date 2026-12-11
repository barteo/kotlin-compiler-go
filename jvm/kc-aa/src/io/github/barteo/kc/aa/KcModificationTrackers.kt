package io.github.barteo.kc.aa

import com.intellij.openapi.util.ModificationTracker
import org.jetbrains.kotlin.analysis.api.platform.modification.KotlinModificationTrackerFactory

/**
 * Trackers that never change: KSP's KotlinAlwaysAccessibleLifetimeTokens
 * (type projections it builds, synthetic annotations) watch the source
 * tracker. kc's own lifetime token ends with the round instead.
 */
internal object KcModificationTrackers : KotlinModificationTrackerFactory {
    override fun createProjectWideSourceModificationTracker(): ModificationTracker = ModificationTracker.NEVER_CHANGED
    override fun createProjectWideLibraryModificationTracker(): ModificationTracker = ModificationTracker.NEVER_CHANGED
}

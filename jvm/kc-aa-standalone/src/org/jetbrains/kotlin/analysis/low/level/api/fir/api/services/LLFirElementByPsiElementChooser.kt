package org.jetbrains.kotlin.analysis.low.level.api.fir.api.services

/**
 * kc-aa-standalone: the key of the low-level FIR API's service that
 * JetBrains' standalone session builder registers. kc resolves no FIR, so
 * nothing asks for it.
 */
abstract class LLFirElementByPsiElementChooser

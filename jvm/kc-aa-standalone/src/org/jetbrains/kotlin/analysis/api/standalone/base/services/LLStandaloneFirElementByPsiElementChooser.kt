package org.jetbrains.kotlin.analysis.api.standalone.base.services

import org.jetbrains.kotlin.analysis.low.level.api.fir.api.services.LLFirElementByPsiElementChooser

/** kc-aa-standalone: the service JetBrains' standalone session builder registers for [LLFirElementByPsiElementChooser]. */
class LLStandaloneFirElementByPsiElementChooser : LLFirElementByPsiElementChooser()

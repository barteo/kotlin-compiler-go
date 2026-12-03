@file:Suppress("DEPRECATION", "DEPRECATION_ERROR")

package io.github.barteo.kc.aa

import com.intellij.psi.PsiElement
import org.jetbrains.kotlin.analysis.api.components.KaScopeContext
import org.jetbrains.kotlin.analysis.api.components.KaScopeImplicitValue
import org.jetbrains.kotlin.analysis.api.components.KaScopeKind
import org.jetbrains.kotlin.analysis.api.components.KaScopeWithKind
import org.jetbrains.kotlin.analysis.api.lifetime.KaLifetimeToken
import org.jetbrains.kotlin.analysis.api.resolution.*
import org.jetbrains.kotlin.analysis.api.scopes.KaScope
import org.jetbrains.kotlin.analysis.api.signatures.KaFunctionSignature
import org.jetbrains.kotlin.analysis.api.signatures.KaVariableSignature
import org.jetbrains.kotlin.analysis.api.symbols.*
import org.jetbrains.kotlin.analysis.api.symbols.markers.KaDeclarationContainerSymbol
import org.jetbrains.kotlin.analysis.api.types.KaClassType
import org.jetbrains.kotlin.analysis.api.types.KaErrorType
import org.jetbrains.kotlin.analysis.api.types.KaType
import org.jetbrains.kotlin.analysis.api.types.KaTypeArgumentWithVariance
import org.jetbrains.kotlin.lexer.KtTokens
import org.jetbrains.kotlin.name.CallableId
import org.jetbrains.kotlin.name.ClassId
import org.jetbrains.kotlin.name.FqName
import org.jetbrains.kotlin.name.Name
import org.jetbrains.kotlin.psi.*
import org.jetbrains.kotlin.resolution.KtResolvable
import org.jetbrains.kotlin.types.Variance

/**
 * What a linter asks of the code, answered from a round's facts ([KcLint]):
 * expression types, calls, the declarations names refer to, and scope
 * contexts. [KcAnalysis] dispatches to it.
 */
internal class KcLintAnalysis(private val a: KcAnalysis, private val s: KcLint) {
    private val round get() = a.round

    // Expressions.

    fun expressionType(e: KtExpression): KaType? {
        classLiteralReceiverType(e)?.let { return it }
        val target = when (e) {
            is KtParenthesizedExpression -> return e.expression?.let(::expressionType)
            is KtLabeledExpression -> return e.baseExpression?.let(::expressionType)
            is KtAnnotatedExpression -> return e.baseExpression?.let(::expressionType)
            // A block a try, a catch, a finally, an if's branch or a when's
            // entry is the value of has its last expression's type, as in
            // kotlinc; the facts give the block none.
            is KtBlockExpression -> if (s.fact(e)?.type == null && isValueBlock(e)) return blockType(e) else e
            is KtTryExpression -> { jumpingFinallyTryType(e)?.let { return it }; e }
            // A call's callee has no type, as in kotlinc, unless it is a
            // value the call invokes: block in block(), start in start(block)
            // through start's operator invoke.
            is KtNameReferenceExpression -> {
                val call = (e.parent as? KtCallExpression)?.takeIf { it.calleeExpression == e }
                if (call != null && s.fact(call)?.call?.invokesValue != true) return null
                // this's name has this's type.
                (e.parent as? KtThisExpression)?.takeIf { it.instanceReference == e } ?: e
            }
            else -> e
        }
        val f = s.fact(target) ?: return null
        val t = f.type ?: return null
        // A type parameter's value that a smart cast makes non-null is
        // T & Any; so is an intersection's, which the facts name as a
        // parameter.
        if (f.flowNonNull && t.parameter) return KcDefinitelyNotNullType(round, s.type(t))
        return s.type(t, nonNull = f.flowNonNull)
    }

    /**
     * The type of a class literal's receiver, java.util.ArrayList in
     * java.util.ArrayList::class: the class it names, as FIR types the
     * qualifier. The facts give the receiver no type.
     */
    private fun classLiteralReceiverType(e: KtExpression): KaType? {
        val literal = e.parent as? KtClassLiteralExpression ?: return null
        if (literal.receiverExpression != e) return null
        val name = when (e) {
            is KtDotQualifiedExpression -> e.selectorExpression as? KtSimpleNameExpression
            is KtSimpleNameExpression -> e
            else -> null
        }
        (name?.let(::resolveReference) as? KaClassSymbol)?.let { return defaultType(it) }
        // Else the class of the literal's KClass<T>.
        val t = s.fact(literal)?.type?.let { s.type(it) } as? KaClassType ?: return null
        return (t.typeArguments.singleOrNull() as? KaTypeArgumentWithVariance)?.type?.let { arg ->
            (arg as? KaClassType)?.symbol?.let(::defaultType)
        }
    }

    /** Whether [b] is the value of the construct it is the body of: a try, a catch, a finally, an if's branch, a when's entry. */
    private fun isValueBlock(b: KtBlockExpression): Boolean = when (val p = b.parent) {
        is KtTryExpression, is KtCatchClause, is KtFinallySection, is KtWhenEntry -> true
        is KtContainerNodeForControlStructureBody -> p.parent is KtIfExpression
        else -> false
    }

    /**
     * The type of a try whose finally block jumps, which the facts give
     * as Nothing (no code after it runs): as kotlinc types it, the
     * common type of its try and catch blocks, Unit in
     * try { } finally { return@l }. When they differ, null: the facts'.
     */
    private fun jumpingFinallyTryType(t: KtTryExpression): KaType? {
        if (t.finallyBlock == null) return null
        val f = s.fact(t)?.type ?: return null
        if (classFq(s.type(f)) != "kotlin.Nothing") return null
        val blocks = listOf(t.tryBlock) + t.catchClauses.map { it.catchBody as? KtBlockExpression ?: return null }
        val types = blocks.map { blockType(it) ?: return null }.filter { classFq(it) != "kotlin.Nothing" }
        return types.distinct().singleOrNull()
    }

    /** A value block's type: its last expression's, or Unit if it has none or ends with a declaration. */
    private fun blockType(b: KtBlockExpression): KaType? = when (val last = b.statements.lastOrNull()) {
        null, is KtDeclaration -> s.unit
        else -> expressionType(last)
    }

    /**
     * The warnings kotlinc reports on [e] that the facts tell: the use of
     * something deprecated, a safe call, !! or elvis on a value that can't
     * be null, a cast that can't succeed and unreachable code. kc reports
     * no warnings itself.
     */
    fun directDiagnostics(e: KtElement): List<org.jetbrains.kotlin.analysis.api.diagnostics.KaDiagnosticWithPsi<*>> {
        if (!s.hasFacts(e.containingKtFile)) return emptyList()
        val out = ArrayList<org.jetbrains.kotlin.analysis.api.diagnostics.KaDiagnosticWithPsi<*>>()
        fun add(name: String, message: String) { out += KcLintDiagnostic(e, name, message, round.token) }
        when (e) {
            // A type's name, whose deprecation is its type's.
            is KtSimpleNameExpression -> (s.fact(e)?.deprecated ?: (e.parent as? KtUserType)?.takeIf { it.referenceExpression == e }?.let { s.fact(it)?.deprecated })?.let { message ->
                if (com.intellij.psi.util.PsiTreeUtil.getParentOfType(e, KtImportDirective::class.java) == null && com.intellij.psi.util.PsiTreeUtil.getParentOfType(e, KtPackageDirective::class.java) == null) {
                    add("DEPRECATION", message)
                }
            }
            is KtSafeQualifiedExpression ->
                if (cantBeNull(e.receiverExpression)) add("UNNECESSARY_SAFE_CALL", "Unnecessary safe call on a non-null receiver.")
            is KtPostfixExpression -> if (e.operationToken == KtTokens.EXCLEXCL && e.baseExpression?.let(::cantBeNull) == true) {
                add("UNNECESSARY_NOT_NULL_ASSERTION", "Unnecessary non-null assertion (!!) on a non-null receiver.")
            }
            is KtBinaryExpression -> if (e.operationToken == KtTokens.ELVIS && e.left?.let(::cantBeNull) == true) {
                add("USELESS_ELVIS", "Elvis operator (?:) always returns the left operand of non-nullable type.")
            }
            is KtBinaryExpressionWithTypeRHS -> if (s.fact(e)?.impossibleCast == true) add("CAST_NEVER_SUCCEEDS", "This cast can never succeed.")
            else -> {}
        }
        // An annotated statement's is its expression's, as FIR reports it:
        // actualCompletion.resume(value) of @Suppress("X") actualCompletion.resume(value).
        val unreachable = e is KtExpression && e !is KtAnnotatedExpression && (s.fact(e)?.unreachable == true ||
            (e.parent as? KtAnnotatedExpression)?.takeIf { it.baseExpression == e }?.let { s.fact(it)?.unreachable } == true)
        if (unreachable) add("UNREACHABLE_CODE", "Unreachable code.")
        // A delegate whose getValue or setValue is deprecated: the facts give the property's delegate the deprecation.
        (e.parent as? KtPropertyDelegate)?.takeIf { it.expression == e }?.let { s.fact(it)?.deprecated }?.let { add("DEPRECATION", it) }
        return out
    }

    /** Whether [e]'s type, after smart casts, is a non-null type that isn't a platform type or a type parameter. */
    private fun cantBeNull(e: KtExpression): Boolean {
        // A safe call's value is nullable, whatever its receiver.
        if (KtPsiUtil.safeDeparenthesize(e) is KtSafeQualifiedExpression) return false
        val t = expressionType(e) ?: return false
        // Not an error type, an unresolved class's or call's.
        return t !is KcFlexibleType && t !is KcTypeParameterType && t !is KaErrorType && !a.isMarkedNullable(t)
    }

    /** The operators for loop [e] calls: its iterator(), hasNext() and next(). */
    fun loopOperators(e: KtForExpression): List<KaSymbol> = s.fact(e)?.operatorCalls?.map { s.callableSymbol(it) }.orEmpty()

    /** The operators delegate [e]'s property calls: its getValue, setValue and provideDelegate. The facts give them the property. */
    fun delegateOperators(e: KtPropertyDelegate): List<KaSymbol> =
        (e.parent as? KtProperty)?.let { s.fact(it) }?.delegatedCalls?.map { s.callableSymbol(it) }.orEmpty()

    fun isUsedAsExpression(e: KtExpression): Boolean =
        s.fact(e)?.usedAsExpression ?: KcMissing.miss("KaSession.isUsedAsExpression without facts", true)

    /**
     * The cases when expression [e]'s branches miss, as kotlinc's
     * exhaustiveness check names them: none with an else branch or
     * branches that cover the subject; an enum's entries, true, false and
     * null; Unknown for a subject of another type, or no subject. The
     * facts name a sealed class's missing subclasses only by their
     * simple names: each is Unknown.
     */
    fun missingCases(e: KtWhenExpression): List<org.jetbrains.kotlin.diagnostics.WhenMissingCase> {
        if (e.elseExpression != null) return emptyList()
        val w = s.fact(e)?.whenInfo ?: return KcMissing.miss("KaSession.computeMissingCases without facts", emptyList())
        if (w.exhaustive) return emptyList()
        if (w.category.isEmpty()) return listOf(org.jetbrains.kotlin.diagnostics.WhenMissingCase.Unknown)
        val enumClass = if (w.category == "enum class") {
            (e.subjectExpression?.let(::expressionType) as? KaClassType)?.classId
        } else {
            null
        }
        return w.missing.map { m ->
            when {
                m == "null" -> org.jetbrains.kotlin.diagnostics.WhenMissingCase.NullIsMissing
                m == "true" && w.category == "boolean" -> org.jetbrains.kotlin.diagnostics.WhenMissingCase.BooleanIsMissing.TrueIsMissing
                m == "false" && w.category == "boolean" -> org.jetbrains.kotlin.diagnostics.WhenMissingCase.BooleanIsMissing.FalseIsMissing
                enumClass != null -> org.jetbrains.kotlin.diagnostics.WhenMissingCase.EnumCheckIsMissing(CallableId(enumClass, Name.identifier(m)))
                else -> org.jetbrains.kotlin.diagnostics.WhenMissingCase.Unknown
            }
        }.ifEmpty { listOf(org.jetbrains.kotlin.diagnostics.WhenMissingCase.Unknown) }
    }

    // Types.

    /** The fully qualified name of [t]'s class, as written or expanded: kotlin.Int. */
    fun classFq(t: KaType): String? = when (val x = round.expand(t)) {
        is KcFlexibleType -> classFq(x.lowerBound)
        is KaClassType -> x.classId.asFqNameString()
        else -> null
    }

    /**
     * Whether [t] is a type of class [fq], nullable or not, as the Analysis
     * API's `isClassType` (and so `isBooleanType`, ...) answers: a flexible
     * type is not a class type.
     */
    fun isClass(t: KaType, fq: String) = (round.expand(t) as? KaClassType)?.classId?.asFqNameString() == fq

    fun isFunctionalInterface(t: KaType): Boolean {
        val c = round.expand(t).let { (it as? KcFlexibleType)?.lowerBound ?: it } as? KaClassType ?: return false
        if (s.isSam(c.classId)) return true
        val sym = c.symbol as? KaNamedClassSymbol ?: return false
        return sym.classKind == KaClassKind.INTERFACE && runCatching { sym.isFun }.getOrDefault(false)
    }

    fun arrayElementType(t: KaType): KaType? = when (val fq = classFq(t)) {
        "kotlin.Array" -> (round.expand(t).let { (it as? KcFlexibleType)?.lowerBound ?: it } as? KaClassType)?.typeArguments?.firstOrNull()?.type
        in primitiveArrays -> s.classType("kotlin/" + fq!!.removePrefix("kotlin.").removeSuffix("Array"), false)
        else -> null
    }

    /** [t]'s supertypes at any depth, nearest first, each class once, as the round's type relations give them. */
    fun allSupertypes(t: KaType): Sequence<KaType> {
        val out = ArrayList<KaType>()
        val seen = HashSet<ClassId>()
        (round.expand(t) as? KaClassType)?.classId?.let(seen::add)
        val queue = ArrayDeque(round.relations.directSupertypes(t))
        while (queue.isNotEmpty()) {
            val st = queue.removeFirst()
            val id = (round.expand(st) as? KaClassType)?.classId
            if (id != null && !seen.add(id)) continue
            out += st
            queue.addAll(round.relations.directSupertypes(st))
        }
        return out.asSequence()
    }

    /** The type of anonymous object [c], whose class id is local, as FIR's. */
    private fun anonymousType(c: KaClassSymbol): KaType {
        val pkg = (c.psi?.containingFile as? KtFile)?.packageFqName ?: FqName.ROOT
        return KcClassType(round, ClassId(pkg, FqName("<anonymous>"), true), local = c)
    }

    fun defaultType(c: KaClassifierSymbol): KaType = when (c) {
        is KaClassSymbol -> c.classId?.let { id ->
            KcClassType(round, id, c.typeParameters.map { p ->
                KcTypeArgument(KcTypeParameterType(round, p.name, p, false), Variance.INVARIANT, round.token)
            })
        } ?: anonymousType(c)
        is KaTypeParameterSymbol -> KcTypeParameterType(round, c.name, c, false)
        // A typealias's is the type it expands to, written as the alias,
        // as FIR's: kotlinx.coroutines.CancellationException is
        // java.util.concurrent.CancellationException, a subtype of Exception.
        is KaTypeAliasSymbol -> when (val expanded = c.expandedType) {
            is KcClassType -> c.classId?.let { id ->
                val alias = KcClassType(round, id, c.typeParameters.map { p ->
                    KcTypeArgument(KcTypeParameterType(round, p.name, p, false), Variance.INVARIANT, round.token)
                }, isAlias = true)
                KcClassType(round, expanded.classId, expanded.typeArguments, expanded.marked, abbrev = alias, raw = expanded.raw)
            } ?: expanded
            else -> expanded
        }
        else -> KcMissing.miss("KaSession.defaultType of ${c.javaClass.simpleName}", KcErrorType(round, c.toString()))
    }

    // Symbols.

    /** The declaration [sym], a symbol of PSI only kc's facts know, is in. */
    fun containingDeclaration(sym: KaSymbol): KaDeclarationSymbol? {
        if (sym is KcLintReceiverParameterSymbol) return sym.owningCallableSymbol as? KaDeclarationSymbol
        val psi = sym.psi ?: return libraryOwner(sym)
        var p = psi.parent
        while (p != null && p !is KtFile) {
            if (p is KtDeclaration && p !is KtDestructuringDeclaration || p is KtFunctionLiteral) {
                s.declarationSymbol(p)?.let { return it }
            }
            p = p.parent
        }
        return null
    }

    /**
     * The class a library callable only the facts know is a member of, as
     * FIR's containingDeclaration: java.util.ArrayList for its get, the
     * class a constructor makes. A top-level callable has none.
     */
    private fun libraryOwner(sym: KaSymbol): KaDeclarationSymbol? {
        val id = when (sym) {
            is KaConstructorSymbol -> sym.containingClassId
            is KaCallableSymbol -> sym.callableId?.classId
            else -> null
        } ?: return null
        return (round.classes[id] ?: round.libraryClass(id)) as? KaDeclarationSymbol
    }

    fun isPublicApi(sym: KaDeclarationSymbol): Boolean {
        var cur: KaDeclarationSymbol? = sym
        while (cur != null) {
            val v = when (cur) {
                is KaClassLikeSymbol -> (cur as? KaNamedClassSymbol)?.visibility ?: KaSymbolVisibility.LOCAL
                is KaCallableSymbol -> visibility(cur)
                else -> KaSymbolVisibility.PUBLIC
            }
            // @PublishedApi internal declarations are public API, as inline functions' bodies see them.
            val published = v == KaSymbolVisibility.INTERNAL &&
                (cur.psi as? KtAnnotated)?.annotationEntries?.any { it.shortName?.asString() == "PublishedApi" } == true
            if (v != KaSymbolVisibility.PUBLIC && v != KaSymbolVisibility.PROTECTED && !published) return false
            cur = a.getContainingDeclaration(cur)
        }
        return true
    }

    private fun visibility(d: KaDeclarationSymbol): KaSymbolVisibility = when (d) {
        is KaLocalVariableSymbol, is KaValueParameterSymbol, is KaAnonymousFunctionSymbol -> KaSymbolVisibility.LOCAL
        is KaNamedFunctionSymbol -> d.visibility
        is KaPropertySymbol -> d.visibility
        is KaConstructorSymbol -> d.visibility
        else -> KaSymbolVisibility.PUBLIC
    }

    /** A source class's own declarations, from its PSI: a class only the facts know. */
    fun members(c: KaDeclarationContainerSymbol): List<KaDeclarationSymbol> {
        val cls = (c as? KaSymbol)?.psi as? KtClassOrObject ?: return emptyList()
        val out = ArrayList<KaDeclarationSymbol>()
        cls.primaryConstructor?.let { pc -> s.declarationSymbol(pc)?.let(out::add) }
        for (d in cls.declarations) {
            if (d is KtClassInitializer) continue
            s.declarationSymbol(d)?.let(out::add)
        }
        return out
    }

    private fun memberDecls(c: KaDeclarationContainerSymbol): List<KaDeclarationSymbol> =
        (c as? KcClassSymbol)?.let(round::declared) ?: members(c)

    // Scope contexts, from PSI: the declarations visible at a position,
    // innermost first, then the file's explicit imports and its package's
    // top-level declarations. kc lists no default imports.

    fun scopeContext(file: KtFile, position: KtElement): KaScopeContext {
        val scopes = ArrayList<KaScopeWithKind>()
        var child: PsiElement = position
        var p: PsiElement? = position.parent
        while (p != null && p !is KtFile) {
            val decls = ArrayList<KaDeclarationSymbol>()
            var kind: (Int) -> KaScopeKind = ::KcLocalScopeKind
            when (p) {
                is KtBlockExpression -> for (st in p.statements) {
                    if (st == child || st.textOffset >= child.textOffset) break
                    when (st) {
                        is KtDestructuringDeclaration -> st.entries.forEach { e -> s.declarationSymbol(e)?.let(decls::add) }
                        is KtNamedDeclaration -> s.declarationSymbol(st)?.let(decls::add)
                    }
                }
                is KtFunctionLiteral -> p.valueParameters.forEach { v -> s.declarationSymbol(v)?.let(decls::add) }
                is KtDeclarationWithBody -> {
                    p.valueParameters.forEach { v -> s.declarationSymbol(v)?.let(decls::add) }
                    (p as? KtTypeParameterListOwner)?.typeParameters?.forEach { t -> s.declarationSymbol(t)?.let(decls::add) }
                }
                is KtForExpression -> if (child == p.body) p.loopParameter?.let { v -> s.declarationSymbol(v)?.let(decls::add) }
                is KtCatchClause -> if (child == p.catchBody) p.catchParameter?.let { v -> s.declarationSymbol(v)?.let(decls::add) }
                is KtClassOrObject -> {
                    (s.declarationSymbol(p) as? KaDeclarationContainerSymbol)?.let { decls += memberDecls(it) }
                    p.typeParameters.forEach { t -> s.declarationSymbol(t)?.let(decls::add) }
                    kind = ::KcTypeScopeKind
                }
            }
            if (decls.isNotEmpty()) scopes += KcScopeWithKind(KcScope(decls, round.token), kind(scopes.size))
            child = p
            p = p.parent
        }
        scopes += importingScopes(file, scopes.size)
        return KcScopeContext(scopes, round.token)
    }

    fun importingScopeContext(file: KtFile): KaScopeContext = KcScopeContext(importingScopes(file, 0), round.token)

    private fun importingScopes(file: KtFile, start: Int): List<KaScopeWithKind> {
        val imported = ArrayList<KaDeclarationSymbol>()
        // A star import's package's declarations in the sources: a
        // typealias Runnable in kotlinx.coroutines collides with
        // java.lang.Runnable in a file that imports kotlinx.coroutines.*.
        val starred = ArrayList<KaDeclarationSymbol>()
        for (d in file.importDirectives) {
            if (d.isAllUnder) {
                d.importedFqName?.let { fq -> s.packageDeclarations(fq).mapNotNullTo(starred) { s.declarationSymbol(it) } }
                continue
            }
            val ref = when (val e = d.importedReference) {
                is KtQualifiedExpression -> e.selectorExpression
                else -> e
            } as? KtSimpleNameExpression
            val sym = ref?.let(::referenced) as? KaDeclarationSymbol
                ?: d.importedFqName?.let { fq -> s.sourceClass(ClassId.topLevel(fq))?.let { s.declarationSymbol(it) } ?: namedClass(fq.pathSegments().map { it.asString() }) }
            if (sym != null) {
                imported += sym
                continue
            }
            // Else the sources' top-level functions and properties it
            // imports, every overload of a function, which the facts name
            // no symbol for in an import.
            val fq = d.importedFqName?.takeIf { !it.isRoot } ?: continue
            s.packageDeclarations(fq.parent())
                .filter { it is KtCallableDeclaration && it.nameAsName == fq.shortName() }
                .mapNotNullTo(imported) { s.declarationSymbol(it) }
        }
        val pkg = s.packageDeclarations(file.packageFqName).mapNotNull { s.declarationSymbol(it) }
        return listOf(
            KcScopeWithKind(KcScope(imported, round.token), KcExplicitSimpleImportingScopeKind(start)),
            KcScopeWithKind(KcScope(pkg, round.token), KcPackageMemberScopeKind(start + 1)),
            KcScopeWithKind(KcScope(starred, round.token), KcExplicitStarImportingScopeKind(start + 2)),
        )
    }

    // Calls.

    /**
     * [e]'s call; for a call kc reported it couldn't resolve, an error with
     * no candidates, as FIR's for an unresolved reference.
     */
    fun resolveToCall(e: KtElement): KaCallInfo? {
        val c = call(e)
        // A call FIR resolves to an error with it the only candidate.
        if (c != null && errorCall(e)) return KcLintErrorCallInfo(e, round.token, listOf(c))
        return c?.let(::KcLintSuccessCallInfo) ?: if (unresolved(e)) KcLintErrorCallInfo(e, round.token) else null
    }

    /** Whether [e]'s call is one FIR resolves to an error whose only candidate it is ([KcFCall.errorCall]). */
    private fun errorCall(e: KtElement): Boolean = when (e) {
        is KtQualifiedExpression -> e.selectorExpression?.let(::errorCall) == true
        is KtCallExpression -> (s.fact(e)?.call ?: s.fact(e.calleeExpression)?.call)?.errorCall == true
        is KtSimpleNameExpression -> (e.parent as? KtCallExpression)?.takeIf { it.calleeExpression == e }?.let(::errorCall) == true
        else -> false
    }

    /**
     * Whether kc reported it couldn't resolve [e]: an unresolved name, the
     * call whose callee it is, or the qualified expression it ends
     * ([KcFact.unresolved]). Not the same as having no fact, which only
     * says kc doesn't know.
     */
    fun unresolved(e: KtElement): Boolean = when (e) {
        is KtParenthesizedExpression -> e.expression?.let(::unresolved) == true
        else -> s.fact(e)?.unresolved == true
    }

    fun resolveSymbol(e: KtResolvable): KaSymbol? = when (e) {
        is KtLabelReferenceExpression -> labelTarget(e)
        is KtSimpleNameExpression -> referenced(e)
        is KtQualifiedExpression -> e.selectorExpression?.let { resolveSymbol(it as KtResolvable) }
        is KtElement -> (call(e) as? KaCallableMemberCall<*, *>)?.partiallyAppliedSymbol?.signature?.symbol
        else -> null
    }

    /**
     * The calls of its delegate's getValue and setValue that delegate [e]'s
     * property makes, as FIR resolves the delegate. The facts give them
     * the property.
     */
    @Suppress("UNCHECKED_CAST")
    fun delegatedPropertyCall(e: KtPropertyDelegate): KaDelegatedPropertyCall? {
        val property = e.parent as? KtProperty ?: return null
        val calls = s.fact(property)?.delegatedCalls.orEmpty()
        fun named(name: String) = calls.firstOrNull { it.simpleName == name }?.let { functionCall(e, it) } as? KaFunctionCall<KaNamedFunctionSymbol>
        val get = named("getValue") ?: return null
        return KcLintDelegatedPropertyCall(get, named("setValue"))
    }

    /** The call [e] makes, as the Analysis API's resolveToCall finds it. */
    fun call(e: KtElement): KaCall? {
        KcStats.count("call(element)", e)
        val c = calls[e] ?: (resolveCall(e) ?: noCall).let { calls.putIfAbsent(e, it) ?: it }
        return c as? KaCall
    }

    /**
     * The calls of elements, as [call] finds them, or [noCall]: rules
     * resolve the same element several times, and a KaCall is immutable.
     */
    private val calls = java.util.concurrent.ConcurrentHashMap<KtElement, Any>()
    private val noCall = Any()

    private fun resolveCall(e: KtElement): KaCall? {
        when (e) {
            is KtQualifiedExpression -> return e.selectorExpression?.let(::call)
            is KtParenthesizedExpression -> return null
            is KtCallExpression -> return functionCall(e, s.fact(e)?.call ?: s.fact(e.calleeExpression)?.call)
            is KtSimpleNameExpression -> {
                val parent = e.parent
                if (parent is KtCallExpression && parent.calleeExpression == e) {
                    // The callee of a value's invocation, block in block(),
                    // is the value's read, as FIR resolves it: the call is
                    // the invoke, which the value is the receiver of.
                    if (invokedValue(parent) == e) s.fact(e)?.let { f -> variableAccess(e, f)?.let { return it } }
                    return call(parent)
                }
                if (parent is KtBinaryExpression && parent.operationReference == e) return call(parent)
                if (parent is KtUnaryExpression && parent.operationReference == e) return call(parent)
                val f = s.fact(e) ?: return null
                if (f.classifier) return null
                return variableAccess(e, f) ?: f.call?.let { functionCall(e, it) }
            }
            is KtBinaryExpression -> {
                if (e.operationToken == KtTokens.EQ) {
                    val left = e.left?.let { if (it is KtQualifiedExpression) it.selectorExpression else it } ?: return null
                    return call(left)
                }
                return s.fact(e)?.call?.let { functionCall(e, it) }
            }
            else -> return s.fact(e)?.call?.let { functionCall(e, it) }
        }
    }

    /** The receiver [e]'s call passes explicitly, if it has one. */
    private fun explicitReceiver(e: KtElement): Pair<KtExpression, Boolean>? {
        val q = e.parent as? KtQualifiedExpression
        if (q != null && q.selectorExpression == e) return q.receiverExpression to (q is KtSafeQualifiedExpression)
        return when (e) {
            is KtBinaryExpression -> {
                val inOp = e.operationToken == KtTokens.IN_KEYWORD || e.operationToken == KtTokens.NOT_IN
                (if (inOp) e.right else e.left)?.let { it to false }
            }
            is KtUnaryExpression -> e.baseExpression?.let { it to false }
            is KtArrayAccessExpression -> e.arrayExpression?.let { it to false }
            else -> null
        }
    }

    /** The value call [e] invokes by its name, block in block(), if it is one. */
    private fun invokedValue(e: KtCallExpression): KtSimpleNameExpression? {
        val callee = e.calleeExpression as? KtSimpleNameExpression ?: return null
        return callee.takeIf { (s.fact(e)?.call ?: s.fact(callee)?.call)?.invokesValue == true }
    }

    private fun receiverValue(e: KtElement, implicit: KcFElem?, passed: KcFType?): KaReceiverValue? {
        // A value's invoke, block(), is dispatched on the value, its
        // explicit receiver in FIR, whatever the call's qualifier.
        (e as? KtCallExpression)?.let(::invokedValue)?.let { v ->
            if (e.parent !is KtQualifiedExpression || (e.parent as KtQualifiedExpression).selectorExpression != e) {
                return KcLintExplicitReceiver(v, false, s.type(s.fact(v)?.type ?: passed))
            }
        }
        explicitReceiver(e)?.let { (expr, safe) ->
            val f = s.fact(expr)
            val declared = f?.type ?: passed
            val explicit = KcLintExplicitReceiver(expr, safe, s.type(declared))
            return if (f?.flowNonNull == true) KcLintSmartCastReceiver(explicit, s.type(declared, nonNull = true)) else explicit
        }
        // A lambda with a receiver, apply { }, receives at its literal:
        // the receiver is its receiver parameter's, as FIR's is.
        val psi = s.psi(implicit)?.let { (it as? KtLambdaExpression)?.functionLiteral ?: it } ?: return null
        val owner: KaSymbol = when (psi) {
            is KtCallableDeclaration -> (s.declarationSymbol(psi) as? KaCallableSymbol)?.receiverParameter ?: s.declarationSymbol(psi)
            else -> s.declarationSymbol(psi)
        } ?: return null
        val type = passed?.let { s.type(it) } ?: (owner as? KaClassSymbol)?.let(::defaultType)
            ?: (owner as? KaReceiverParameterSymbol)?.returnType ?: return null
        return KcLintImplicitReceiver(owner, type)
    }

    private fun functionCall(e: KtElement, c: KcFCall?): KaCall? {
        if (c == null) return null
        val sym = s.callableSymbol(c) as? KaFunctionSymbol ?: return null
        val receiver = receiverValue(e, c.implicitReceiver, c.receiver)
        val params = sym.valueParameters
        val paramSigs = params.mapIndexed { i, p ->
            KcLintVariableSignature<KaValueParameterSymbol>(
                p, p.name,
                c.params.getOrNull(i)?.let { if (it.vararg) lintVarargElement(s, it.type) else s.type(it.type) } ?: p.returnType,
            )
        }
        val sig = KcLintFunctionSignature<KaFunctionSymbol>(
            sym, s.type(c.returnType ?: c.declaredReturnType), c.declaredReceiver?.let { s.type(it) }, paramSigs,
        )
        val pas = if (c.extension) KcLintPartiallyApplied<KaFunctionSymbol, KaFunctionSignature<KaFunctionSymbol>>(sig, null, receiver)
        else KcLintPartiallyApplied(sig, receiver, null)
        val mapping = LinkedHashMap<KtExpression, KaVariableSignature<KaValueParameterSymbol>>()
        arguments(e).forEachIndexed { i, arg ->
            val p = c.argumentMapping.getOrNull(i) ?: return@forEachIndexed
            if (arg != null && p >= 0 && p < paramSigs.size) mapping[arg] = paramSigs[p]
        }
        return KcLintSimpleFunctionCall(pas, mapping, c.invokesValue)
    }

    /** The arguments of [e]'s call, in kc's order: the value arguments, then a trailing lambda. */
    private fun arguments(e: KtElement): List<KtExpression?> = when (e) {
        is KtCallElement -> e.valueArguments.map { it.getArgumentExpression() }
        is KtSimpleNameExpression -> (e.parent as? KtCallExpression)?.let(::arguments) ?: emptyList()
        is KtBinaryExpression -> {
            val inOp = e.operationToken == KtTokens.IN_KEYWORD || e.operationToken == KtTokens.NOT_IN
            listOf(if (inOp) e.left else e.right)
        }
        is KtArrayAccessExpression -> e.indexExpressions
        else -> emptyList()
    }

    private fun variableAccess(e: KtSimpleNameExpression, f: KcFact): KaCall? {
        val sym = s.sym(f.symbol)
        val getter = f.accessors.firstOrNull()
        val vs: KaVariableSymbol = when {
            sym == null && getter == null -> return null
            sym != null && (sym.kind == KcFSym.LOCAL || sym.kind == KcFSym.PARAMETER) -> s.symbol(sym) as? KaVariableSymbol
            sym != null && sym.kind == KcFSym.PROPERTY || getter != null ->
                s.propertySymbol(sym?.takeIf { it.kind == KcFSym.PROPERTY }, getter, f.accessors.getOrNull(1), at = e) as? KaVariableSymbol
            else -> null
        } ?: return null
        // The signature has the variable's type; the fact's is the
        // expression's, which a safe call (a?.b) makes nullable.
        val safeSelector = (e.parent as? KtSafeQualifiedExpression)?.selectorExpression == e
        // A Java getter's T! stays T! there.
        val platform = safeSelector && getter?.declaredReturnType?.platform == true
        val type = getter?.returnType?.let { s.type(it) }
            ?: f.type?.takeIf { platform && !it.parameter }?.let {
                s.type(KcFType(it.name, it.classId, it.flags and 2.inv() or 5, it.owner, it.projection, it.args, it.supertypes))
            }
            ?: f.type?.let { s.type(it, nonNull = safeSelector && !it.parameter && !a.isMarkedNullable(vs.returnType)) }
            ?: vs.returnType
        val sig = KcLintVariableSignature<KaVariableSymbol>(vs, vs.name, type)
        val receiver = receiverValue(e, f.implicitReceiver, getter?.receiver)
        val extension = getter?.extension == true
        val pas = KcLintPartiallyApplied<KaVariableSymbol, KaVariableSignature<KaVariableSymbol>>(
            sig, if (extension) null else receiver, if (extension) receiver else null,
        )
        return KcLintVariableAccessCall(pas, accessKind(e))
    }

    private fun accessKind(e: KtSimpleNameExpression): KaVariableAccessCall.Kind {
        var x: KtExpression = e
        (x.parent as? KtQualifiedExpression)?.takeIf { it.selectorExpression == x }?.let { x = it }
        val b = x.parent as? KtBinaryExpression
        return if (b != null && b.operationToken == KtTokens.EQ && b.left == x) KcLintWrite(b.right) else KcLintRead
    }

    /** The declaration a name refers to. */
    fun referenced(e: KtSimpleNameExpression): KaSymbol? {
        KcStats.count("referenced(element)", e)
        val r = references[e] ?: ((if (e is KtOperationReferenceExpression) operatorTarget(e) else resolveReference(e)) ?: noCall).let { references.putIfAbsent(e, it) ?: it }
        return r as? KaSymbol
    }

    /**
     * The declarations names refer to, as [referenced] finds them, or
     * [noCall]: rules resolve the same name several times, and the
     * session's symbols are shared.
     */
    private val references = java.util.concurrent.ConcurrentHashMap<KtSimpleNameExpression, Any>()

    private fun resolveReference(e: KtSimpleNameExpression): KaSymbol? {
        // A qualified type's name, java.util.Map.Entry's Entry, names the
        // class it spells, as kotlinc resolves it: a Java class the facts
        // name as the Kotlin class it maps to (kotlin.collections.MutableMap.MutableEntry).
        (e.parent as? KtUserType)?.takeIf { it.referenceExpression == e && it.qualifier != null }?.let(::writtenClass)?.let { return it }
        (e.parent as? KtThisExpression)?.takeIf { it.instanceReference == e }?.let { thisTarget(it)?.let { t -> return t } }
        val f = s.fact(e) ?: return refTarget(e) ?: typeName(e) ?: annotationArgument(e) ?: qualifierName(e)
        val sym = s.sym(f.symbol)
        f.call?.let { c ->
            // A read of a property that calls its getter, passing context
            // arguments, names the property, not the getter: the class
            // path's, or one of the sources, whose getter is declared.
            if (sym?.kind == KcFSym.PROPERTY && (f.accessors.any { it.name == c.name } || s.psi(c.declaration) is KtPropertyAccessor)) {
                return s.propertySymbol(sym, f.accessors.firstOrNull())
            }
            invokedObject(e, c)?.let { return it }
            // A constructor call's callee names the constructor; a call's, the function.
            if (!c.valueInvocation) return s.callableSymbol(c, sym)
        }
        if (sym == null) {
            f.accessors.firstOrNull()?.let { return s.propertySymbol(null, it) }
            return qualifierName(e)
        }
        if (sym.kind == KcFSym.PROPERTY) return s.propertySymbol(sym, f.accessors.firstOrNull(), f.accessors.getOrNull(1), at = e)
        return s.symbol(sym)
    }

    /**
     * The operator function the operation [e] of a unary or binary
     * expression calls, as kotlinc resolves it: the plus of a + b, a
     * Foo.unaryMinus() of -foo. A sign of a number literal, -3, names
     * none: kotlinc folds it into the constant.
     */
    private fun operatorTarget(e: KtOperationReferenceExpression): KaSymbol? {
        val parent = e.parent as? KtOperationExpression ?: return null
        if (parent.operationReference != e) return null
        if (parent is KtPrefixExpression && KtPsiUtil.safeDeparenthesize(parent.baseExpression ?: return null) is KtConstantExpression &&
            (e.getReferencedNameElementType() == KtTokens.MINUS || e.getReferencedNameElementType() == KtTokens.PLUS)
        ) {
            return null
        }
        return (call(parent) as? KaCallableMemberCall<*, *>)?.partiallyAppliedSymbol?.signature?.symbol
    }

    /**
     * The object whose invoke operator call [c] by name [e] calls: the
     * companion of interface ProcessingSpec for ProcessingSpec {} with a
     * companion's operator fun invoke, as kotlinc resolves the name; the
     * call is the invoke. The facts give the name the call.
     */
    private fun invokedObject(e: KtSimpleNameExpression, c: KcFCall): KaSymbol? {
        if (!c.operator || c.simpleName != "invoke" || c.extension || e.getReferencedName() == "invoke") return null
        val id = c.receiver?.classId?.takeIf { it.isNotEmpty() } ?: c.ownerClassId.takeIf { it.isNotEmpty() } ?: return null
        val classId = runCatching { ClassId.fromString(id) }.getOrNull() ?: return null
        val cls = (round.classes[classId] ?: round.libraryClass(classId)) as? KaClassSymbol ?: return null
        return cls.takeIf { it.classKind == KaClassKind.OBJECT || it.classKind == KaClassKind.COMPANION_OBJECT }
    }

    /**
     * What the name of callable reference C::m, m, resolves to: the
     * function or constructor its call names, or the property it reads,
     * as kotlinc resolves it. The facts give them the reference
     * expression, not the name.
     */
    private fun refTarget(e: KtSimpleNameExpression): KaSymbol? {
        val ref = e.parent as? KtCallableReferenceExpression ?: return null
        if (ref.callableReference != e) return null
        val f = s.fact(ref) ?: return null
        f.call?.let { return s.callableSymbol(it) }
        // A property's reference, C::p: the property.
        val sym = s.sym(f.symbol) ?: return null
        return if (sym.kind == KcFSym.PROPERTY) s.propertySymbol(sym, null) else s.symbol(sym)
    }

    /**
     * What the label of return@map resolves to: the function or lambda
     * the return leaves, as kotlinc resolves it. Labels of break and
     * continue name loops, no symbols.
     */
    private fun labelTarget(e: KtLabelReferenceExpression): KaSymbol? {
        val ret = (e.parent as? KtContainerNode)?.parent as? KtReturnExpression ?: return null
        if (ret.getTargetLabel() != e) return null
        return when (val target = s.psi(s.fact(ret)?.returnTarget)) {
            is KtLambdaExpression -> s.declarationSymbol(target.functionLiteral)
            is KtDeclaration -> s.declarationSymbol(target)
            else -> null
        }
    }

    /**
     * What this's reference resolves to: the class or object whose instance
     * it is, or the receiver parameter of the function or lambda.
     */
    private fun thisTarget(e: KtThisExpression): KaSymbol? {
        val target = s.psi(s.fact(e)?.receiverTarget) ?: return null
        return when (target) {
            is KtClassOrObject, is KtObjectLiteralExpression -> s.declarationSymbol(target)
            is KtLambdaExpression -> (s.declarationSymbol(target.functionLiteral) as? KaCallableSymbol)?.receiverParameter
            is KtCallableDeclaration -> (s.declarationSymbol(target) as? KaCallableSymbol)?.receiverParameter
            else -> null
        }
    }

    /**
     * The property a simple name in an annotation's argument refers to,
     * message in @Deprecated(message = message): kc evaluates the
     * arguments, but has no facts on them. The name is looked up in the
     * classes and objects around the annotation, their companions', and
     * the file's top level.
     */
    private fun annotationArgument(e: KtSimpleNameExpression): KaSymbol? {
        if (e !is KtNameReferenceExpression || e.parent is KtQualifiedExpression && (e.parent as KtQualifiedExpression).selectorExpression == e) return null
        val arg = com.intellij.psi.util.PsiTreeUtil.getParentOfType(e, KtValueArgument::class.java) ?: return null
        if (com.intellij.psi.util.PsiTreeUtil.getParentOfType(arg, KtAnnotationEntry::class.java) == null) return null
        if (arg.getArgumentName()?.referenceExpression == e) return null
        val name = e.getReferencedName()
        fun find(ds: List<KtDeclaration>): KtProperty? = ds.firstOrNull { it is KtProperty && it.name == name } as KtProperty?
        var c = com.intellij.psi.util.PsiTreeUtil.getParentOfType(e, KtClassOrObject::class.java)
        while (c != null) {
            val p = find(c.declarations) ?: (c as? KtClass)?.companionObjects?.firstNotNullOfOrNull { find(it.declarations) }
            if (p != null) return s.declarationSymbol(p)
            c = com.intellij.psi.util.PsiTreeUtil.getParentOfType(c, KtClassOrObject::class.java)
        }
        return find(e.containingKtFile.declarations)?.let(s::declarationSymbol)
    }

    /**
     * The class the name of a type refers to: kc's facts are on the
     * USER_TYPE, not on its name. A qualified name refers to the class
     * written, as in kotlinc: java.lang.annotation.Annotation is the Java
     * interface, not kotlin.Annotation, the type kc maps it to.
     */
    private fun typeName(e: KtSimpleNameExpression): KaSymbol? {
        val u = e.parent as? KtUserType ?: return null
        if (u.referenceExpression != e) return null
        val f = s.fact(u) ?: return null
        val t = f.type ?: return null
        if (u.qualifier != null) writtenClass(u)?.let { return it }
        // A typealias names its expansion's class: the alias, as the fact
        // names it for one in the sources, or as an import of the name does.
        f.importableName?.takeIf { it.isNotEmpty() }?.let { n -> round.typeAlias(ClassId.topLevel(FqName(n)))?.let { return it } }
        val id = t.classId.takeIf { it.isNotEmpty() } ?: return null
        val classId = runCatching { ClassId.fromString(id) }.getOrNull() ?: return null
        importedAlias(e.containingKtFile, e.getReferencedName(), classId)?.let { return it }
        return round.classes[classId] ?: round.libraryClass(classId)
    }

    /**
     * What a name of a qualified expression's dotted prefix that the facts
     * have nothing on refers to, as kotlinc resolves it: the class or the
     * package the prefix up to it spells. A.Companion.foo()'s A, which kc
     * resolves with Companion, is the class Companion is nested in;
     * kotlin.collections.List::class's kotlin and collections are
     * packages, its List the class.
     */
    private fun qualifierName(e: KtSimpleNameExpression): KaSymbol? {
        if (e !is KtNameReferenceExpression) return null
        val parent = e.parent as? KtDotQualifiedExpression
        val names = when {
            parent == null -> listOf(e.getReferencedName())
            parent.selectorExpression == e -> dottedNames(parent) ?: return null
            parent.receiverExpression == e -> listOf(e.getReferencedName())
            else -> return null
        }
        if (names.size > 1) {
            namedClassLike(names)?.let { return it }
            // A class nested in the class the receiver names.
            val receiver = (parent?.receiverExpression as? KtNameReferenceExpression ?: (parent?.receiverExpression as? KtDotQualifiedExpression)?.selectorExpression as? KtNameReferenceExpression)
                ?.let { resolveReference(it) as? KaClassLikeSymbol }
            receiver?.classId?.createNestedClassId(e.getReferencedNameAsName())?.let { id -> (round.classes[id] ?: round.libraryClass(id))?.let { return it } }
        }
        if (names.size == 1) {
            // The class the next name is nested in, if the facts name a class
            // with it (A.Companion's Companion): not this fallback, which would
            // ask for this name again.
            val next = (parent?.takeIf { it.receiverExpression == e }?.selectorExpression as? KtSimpleNameExpression)
                ?.let { s.fact(it) }?.let { s.sym(it.symbol) }?.takeIf { it.kind == KcFSym.CLASS }
                ?.let { s.symbol(it) as? KaClassLikeSymbol }
            // A library class's outer class, kotlin.Int of Int.Companion, by its class id.
            val outer = next?.let(::containingDeclaration) as? KaClassLikeSymbol
                ?: next?.classId?.outerClassId?.let { round.classes[it] ?: round.libraryClass(it) }
            (outer as? KaClassLikeSymbol)?.takeIf { it.name == e.getReferencedNameAsName() }?.let { return it }
            simpleClassName(e.containingKtFile, e.getReferencedName())?.let { return it }
        }
        val fq = FqName.fromSegments(names)
        return if (round.packageExists(fq)) round.packageSymbol(fq) else null
    }

    /** The names of a dotted chain of simple names, a.b.C, or null if it has another part. */
    private fun dottedNames(x: KtExpression): List<String>? = when (x) {
        is KtNameReferenceExpression -> listOf(x.getReferencedName())
        is KtDotQualifiedExpression -> {
            val selector = x.selectorExpression as? KtNameReferenceExpression
            selector?.let { dottedNames(x.receiverExpression)?.plus(it.getReferencedName()) }
        }
        else -> null
    }

    /** The class a simple [name] names in [file]: one an explicit import names, or one of the file's package. */
    private fun simpleClassName(file: KtFile, name: String): KaSymbol? {
        for (d in file.importDirectives) {
            if (d.isAllUnder || d.importedName?.asString() != name) continue
            val fq = d.importedFqName ?: continue
            namedClassLike(fq.pathSegments().map { it.asString() })?.let { return it }
        }
        val id = ClassId(file.packageFqName, Name.identifier(name))
        return round.classes[id] ?: round.typeAlias(id)
    }

    /** The typealias an explicit import names [name] that expands to class [classId], as kotlin.concurrent.Volatile to kotlin.jvm.Volatile. */
    private fun importedAlias(file: KtFile, name: String, classId: ClassId): KaSymbol? {
        for (d in file.importDirectives) {
            if (d.isAllUnder || d.importedName?.asString() != name) continue
            val fq = d.importedFqName ?: continue
            val alias = round.typeAlias(ClassId.topLevel(fq)) ?: continue
            if ((alias.expandedType as? org.jetbrains.kotlin.analysis.api.types.KaClassType)?.classId == classId) return alias
        }
        return null
    }

    /** The class a qualified type's name spells, a.b.C.D: package a.b and class C.D, or a.b.C and D, and so on. */
    private fun writtenClass(u: KtUserType): KaSymbol? {
        val parts = generateSequence(u) { it.qualifier }.map { it.referencedName }.toList()
        if (parts.any { it == null }) return null
        return namedClassLike(parts.filterNotNull().asReversed())
    }

    /** The class a fully qualified name names: package a.b and class C.D, or a.b.C and D, and so on. */
    private fun namedClass(names: List<String>): KaClassSymbol? {
        for (i in names.size - 1 downTo 1) {
            val id = ClassId(FqName.fromSegments(names.subList(0, i)), FqName.fromSegments(names.subList(i, names.size)), false)
            (round.classes[id] ?: round.libraryClass(id))?.let { return it }
        }
        return null
    }

    /** The class or top-level typealias a fully qualified name names. */
    private fun namedClassLike(names: List<String>): KaSymbol? =
        namedClass(names) ?: names.takeIf { it.size > 1 }?.let { round.typeAlias(ClassId.topLevel(FqName.fromSegments(it))) }

    companion object {
        val primitives = setOf("kotlin.Int", "kotlin.Long", "kotlin.Short", "kotlin.Byte", "kotlin.Char", "kotlin.Boolean", "kotlin.Float", "kotlin.Double")
        val primitiveArrays = primitives.map { it + "Array" }.toSet()
        val functionClass = Regex("""kotlin\.Function\d+""")
    }
}

internal class KcScopeContext(override val scopes: List<KaScopeWithKind>, override val token: KaLifetimeToken) : KaScopeContext {
    override val implicitValues: List<KaScopeImplicitValue> get() = emptyList()
    override val possibleSmartCasts: List<org.jetbrains.kotlin.analysis.api.components.KaSmartCastPossibility> get() = emptyList()
}

internal class KcScopeWithKind(override val scope: KaScope, override val kind: KaScopeKind) : KaScopeWithKind {
    override val token get() = scope.token
}

internal class KcLocalScopeKind(override val indexInTower: Int) : KaScopeKind.LocalScope
internal class KcTypeScopeKind(override val indexInTower: Int) : KaScopeKind.TypeScope
internal class KcExplicitSimpleImportingScopeKind(override val indexInTower: Int) : KaScopeKind.ExplicitSimpleImportingScope
internal class KcPackageMemberScopeKind(override val indexInTower: Int) : KaScopeKind.PackageMemberScope
internal class KcExplicitStarImportingScopeKind(override val indexInTower: Int) : KaScopeKind.ExplicitStarImportingScope

/**
 * The compiler warnings a linter reads ([KcLintAnalysis.directDiagnostics]),
 * told by their factory names, as kotlinc's. kc's DEPRECATION has the
 * deprecation's message as its default message.
 */
internal class KcLintDiagnostic(
    override val psi: PsiElement,
    override val factoryName: String,
    override val defaultMessage: String,
    override val token: KaLifetimeToken,
    override val severity: org.jetbrains.kotlin.analysis.api.diagnostics.KaSeverity = org.jetbrains.kotlin.analysis.api.diagnostics.KaSeverity.WARNING,
) : org.jetbrains.kotlin.analysis.api.diagnostics.KaDiagnosticWithPsi<PsiElement> {
    override val textRanges: Collection<com.intellij.openapi.util.TextRange> get() = listOf(psi.textRange)
    override val diagnosticClass get() = KcLintDiagnostic::class
    override val isSuppressed: Boolean get() = false
}

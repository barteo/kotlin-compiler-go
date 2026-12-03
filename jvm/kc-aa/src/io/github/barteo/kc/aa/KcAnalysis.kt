package io.github.barteo.kc.aa

import com.intellij.openapi.project.Project
import com.intellij.psi.PsiClass
import com.intellij.psi.PsiElement
import com.intellij.psi.PsiMember
import com.intellij.psi.search.GlobalSearchScope
import com.intellij.psi.util.PsiTreeUtil
import org.jetbrains.kotlin.analysis.api.KaSession
import org.jetbrains.kotlin.analysis.api.internals.KaInternals
import org.jetbrains.kotlin.analysis.api.KaExperimentalApi
import org.jetbrains.kotlin.analysis.api.symbols.KaClassKind
import org.jetbrains.kotlin.analysis.api.annotations.KaAnnotationTarget
import org.jetbrains.kotlin.analysis.api.annotations.KaAnnotationValue
import org.jetbrains.kotlin.analysis.api.lifetime.KaLifetimeToken
import org.jetbrains.kotlin.analysis.api.projectStructure.KaModule
import org.jetbrains.kotlin.analysis.api.scopes.KaScope
import org.jetbrains.kotlin.analysis.api.session.KaSessionProvider
import org.jetbrains.kotlin.analysis.api.symbols.*
import org.jetbrains.kotlin.analysis.api.symbols.markers.KaDeclarationContainerSymbol
import org.jetbrains.kotlin.analysis.api.signatures.KaCallableSignature
import org.jetbrains.kotlin.analysis.api.signatures.KaFunctionSignature
import org.jetbrains.kotlin.analysis.api.signatures.KaVariableSignature
import org.jetbrains.kotlin.analysis.api.types.KaClassType
import org.jetbrains.kotlin.analysis.api.types.KaSubstitutor
import org.jetbrains.kotlin.analysis.api.components.KaDiagnosticCheckerFilter
import org.jetbrains.kotlin.analysis.api.components.KaSubtypingErrorTypePolicy
import org.jetbrains.kotlin.analysis.api.diagnostics.KaDiagnosticWithPsi
import org.jetbrains.kotlin.analysis.api.types.KaType
import org.jetbrains.kotlin.load.kotlin.TypeMappingMode
import org.jetbrains.kotlin.name.ClassId
import org.jetbrains.kotlin.name.FqName
import org.jetbrains.kotlin.name.Name
import org.jetbrains.kotlin.psi.*
import org.jetbrains.kotlin.types.Variance
import org.jetbrains.org.objectweb.asm.Type
import java.lang.reflect.InvocationHandler
import java.lang.reflect.InvocationTargetException
import java.lang.reflect.Method
import java.lang.reflect.Proxy
import java.util.concurrent.ConcurrentHashMap

/**
 * The `KaSession` members kc implements. A [KaSession] is a proxy (see
 * [session]) that calls the method of this class with the interface
 * method's name and parameter types; extension members take their receiver
 * first, as they compile. Any other abstract member throws
 * `UnsupportedOperationException("kc: KaSession.name(...)")`, and default
 * members run their default body.
 */
@Suppress("unused") // called reflectively
class KcAnalysis internal constructor(
    internal val round: KcRound,
    private val module: KaModule,
    private val libraryModule: KaModule,
    /** The facts of the sources' code, for a linter ([KcStandalone]); none for KSP. */
    internal val lint: KcLint? = null,
    /**
     * The module's multiplatform fragments, for a linter's session of them;
     * null for one platform compilation, as stock detekt-cli's single module.
     */
    private val fragments: KcFragments? = null,
) {
    fun getToken(): KaLifetimeToken = round.token
    fun getUseSiteModule(): KaModule = module
    /**
     * The whole project: KSP reads library class files through the core
     * environment's Java file manager in this scope (checked exceptions,
     * declaration order, backing fields, Java annotation defaults).
     */
    fun getAnalysisScope(): GlobalSearchScope = GlobalSearchScope.allScope(module.project)

    // KaSymbolProvider
    fun getSymbol(file: KtFile): KaFileSymbol = round.byPsi[file] as? KaFileSymbol ?: noSymbol(file)
    fun getSymbol(declaration: KtDeclaration): KaDeclarationSymbol {
        // A linter's local variable (isLocalVariable) is the symbol its
        // references resolve to (KcLint.declarationSymbol), not the
        // property KSP's model has.
        if (lint != null && isLocalVariable(declaration)) lint.declarationSymbol(declaration)?.let { return it }
        return round.byPsi[declaration] as? KaDeclarationSymbol ?: lint?.declarationSymbol(declaration) ?: noSymbol(declaration)
    }
    fun getSymbol(c: KtClassOrObject): KaClassSymbol? = round.byPsi[c] as? KaClassSymbol ?: lint?.declarationSymbol(c) as? KaClassSymbol
    fun getNamedClassSymbol(c: KtClassOrObject): KaNamedClassSymbol? =
        round.byPsi[c] as? KaNamedClassSymbol ?: lint?.declarationSymbol(c) as? KaNamedClassSymbol
    // The symbols of declarations of a kind, which the Analysis API types more narrowly.
    fun getSymbol(d: KtNamedFunction): KaFunctionSymbol = getSymbol(d as KtDeclaration) as KaFunctionSymbol
    fun getSymbol(d: KtProperty): KaVariableSymbol = getSymbol(d as KtDeclaration) as KaVariableSymbol
    fun getSymbol(d: KtParameter): KaVariableSymbol = getSymbol(d as KtDeclaration) as KaVariableSymbol
    fun getSymbol(d: KtFunctionLiteral): KaAnonymousFunctionSymbol = getSymbol(d as KtDeclaration) as KaAnonymousFunctionSymbol
    fun getSymbol(d: KtObjectLiteralExpression): KaAnonymousObjectSymbol =
        (lint?.declarationSymbol(d) ?: noSymbol(d)) as KaAnonymousObjectSymbol
    fun getSymbol(d: KtObjectDeclaration): KaClassSymbol = getSymbol(d as KtDeclaration) as KaClassSymbol
    fun getSymbol(d: KtDestructuringDeclaration): KaDestructuringDeclarationSymbol =
        getSymbol(d as KtDeclaration) as KaDestructuringDeclarationSymbol
    fun getSymbol(d: KtDestructuringDeclarationEntry): KaVariableSymbol = getSymbol(d as KtDeclaration) as KaVariableSymbol
    fun getSymbol(d: KtTypeParameter): KaTypeParameterSymbol = getSymbol(d as KtDeclaration) as KaTypeParameterSymbol
    fun getSymbol(d: KtConstructor<*>): KaConstructorSymbol = getSymbol(d as KtDeclaration) as KaConstructorSymbol
    fun getSymbol(d: KtTypeAlias): KaTypeAliasSymbol = getSymbol(d as KtDeclaration) as KaTypeAliasSymbol
    fun getSymbol(d: KtPropertyAccessor): KaPropertyAccessorSymbol = getSymbol(d as KtDeclaration) as KaPropertyAccessorSymbol
    fun restoreSymbol(p: org.jetbrains.kotlin.analysis.api.symbols.pointers.KaSymbolPointer<*>): KaSymbol? =
        p.restoreSymbol(session(this))
    // KaJavaInteroperabilityComponent: the Java sources' classes and members.
    fun getNamedClassSymbol(c: PsiClass): KaNamedClassSymbol? {
        round.symbolOf(c)?.let { return it as? KaNamedClassSymbol }
        round.libraryClass(round.javaClassId(c) ?: return null)
        return round.symbolOf(c) as? KaNamedClassSymbol
    }
    fun getCallableSymbol(m: PsiMember): KaCallableSymbol? {
        m.containingClass?.let(::getNamedClassSymbol)
        return round.symbolOf(m) as? KaCallableSymbol
    }

    fun findClass(classId: ClassId): KaClassSymbol? = round.classes[classId] ?: round.libraryClass(classId)
    fun findClassLike(classId: ClassId): KaClassLikeSymbol? =
        round.classes[classId] ?: round.typeAliases[classId] ?: round.libraryClass(classId) ?: round.typeAlias(classId)
    /**
     * The type alias [classId], as FIR finds it. For a linter, an actual
     * typealias of the sources has an expect class of its name: in one
     * platform compilation, where both are declarations of one module, FIR
     * finds the expect class, not the typealias; with fragments, code of a
     * fragment that doesn't see the typealias's ([KcUseSite]) finds the
     * expect class too.
     */
    fun findTypeAlias(classId: ClassId): KaTypeAliasSymbol? {
        val alias = round.typeAlias(classId) ?: return null
        if (lint == null) return alias
        val psi = alias.psi as? KtTypeAlias ?: return alias
        if (!psi.hasModifier(org.jetbrains.kotlin.lexer.KtTokens.ACTUAL_KEYWORD)) return alias
        val fs = fragments ?: return null
        val useSite = KcUseSite.path() ?: return alias
        val declared = psi.containingKtFile.virtualFile?.path ?: return alias
        return alias.takeIf { fs.sees(useSite, declared) }
    }
    fun findPackage(fqName: FqName): KaPackageSymbol? = if (round.packageExists(fqName)) round.packageSymbol(fqName) else null
    fun findTopLevelCallables(packageFqName: FqName, name: Name): Sequence<KaCallableSymbol> =
        round.topLevelCallables(packageFqName, name).asSequence()

    // KaScopeProvider
    fun getFileScope(file: KaFileSymbol): KaScope = KcScope((file as KcFileSymbol).declarations, round.token)
    /** The package's declarations; no subpackages (`getPackageSymbols` is empty). */
    fun getPackageScope(p: KaPackageSymbol): KaScope = KcScope(round.packageDeclarations(p.fqName), round.token)
    fun getDeclaredMemberScope(s: KaDeclarationContainerSymbol): KaScope =
        KcScope(members(s).filterNot { isStatic(it) }, round.token)
    fun getStaticDeclaredMemberScope(s: KaDeclarationContainerSymbol): KaScope =
        KcScope(members(s).filter { isStatic(it) }, round.token)
    fun getCombinedDeclaredMemberScope(s: KaDeclarationContainerSymbol): KaScope = KcScope(members(s), round.token)
    fun getStaticMemberScope(s: KaDeclarationContainerSymbol): KaScope = when (s) {
        is KcClassSymbol -> KcScope(round.members(s).statics, round.token)
        is KcLibraryClassSymbol -> KcScope(emptyList(), round.token)
        else -> if (lint != null) KcScope(emptyList(), round.token) else unsupported("static member scope of $s")
    }

    /** Declared and inherited non-static callables, non-static nested classes and constructors. */
    fun getMemberScope(s: KaDeclarationContainerSymbol): KaScope = when (s) {
        is KcClassSymbol -> KcScope(
            round.members(s).callables + s.members.filter { it is KaConstructorSymbol || it is KaClassSymbol && !isStatic(it) },
            round.token,
        )
        is KcLibraryClassSymbol -> KcScope(emptyList(), round.token)
        else -> if (lint != null) KcScope(members(s), round.token) else unsupported("member scope of $s")
    }

    // KaEvaluator: only the expressions kc evaluated, annotation arguments
    // and annotation parameters' defaults.
    fun evaluateAsAnnotationValue(expr: KtExpression): KaAnnotationValue? {
        round.reach(expr)
        return round.values[expr]
    }

    // KaSymbolRelationProvider
    fun getContainingSymbol(s: KaSymbol): KaSymbol? = when (s) {
        is KcFakeOverride -> s.owner
        is KcSyntheticPropertySymbol -> s.owner
        is KcSyntheticGetterSymbol -> s.property
        is KcSyntheticSetterSymbol -> s.property
        is KcRenamedFunctionSymbol -> s.owner
        is KcFakeGetterSymbol -> s.property
        is KcLintLibraryGetterSymbol -> s.property
        is KcLintLibrarySetterSymbol -> s.property
        is KcFakeSetterSymbol -> s.property
        is KcFakeValueParameterSymbol -> s.owner
        is KcFakeReceiverParameterSymbol -> s.owningCallableSymbol
        is KcClassSymbol -> s.info.parent.takeUnless { it is KaFileSymbol || it is KaPackageSymbol }
        is KcFunctionSymbol -> s.info.parent.takeUnless { it is KaFileSymbol || it is KaPackageSymbol }
        is KcPropertySymbol -> s.info.parent.takeUnless { it is KaFileSymbol || it is KaPackageSymbol }
        is KcContextParameterSymbol -> s.info.parent
        is KcJavaAnnotationPropertySymbol -> s.info.parent
        is KcTypeAliasSymbol -> s.info.parent.takeUnless { it is KaFileSymbol || it is KaPackageSymbol }
        is KcConstructorSymbol -> s.info.parent
        is KcEnumEntrySymbol -> s.info.parent
        is KcEnumEntryInitializerSymbol -> s.entry
        is KcValueParameterSymbol -> s.info.parent
        is KcTypeParameterSymbol -> s.info.parent
        is KcJavaFieldSymbol -> s.info.parent
        is KcGetterSymbol -> s.property
        is KcSetterSymbol -> s.property
        is KcBackingFieldSymbol -> s.owningProperty
        is KcLibraryClassSymbol -> null
        // A type parameter the model has no owner for: a Java constructor's, which FIR drops too.
        is KcLibraryTypeParameterSymbol -> null
        is KcPackageSymbol -> null
        is KcReceiverParameterSymbol -> s.owningCallableSymbol
        else -> if (lint != null) linted.containingDeclaration(s) else unsupported("containingSymbol of $s")
    }

    /** The declaration [s] is in: its containing symbol, unless that's a file or package. */
    fun getContainingDeclaration(s: KaSymbol): KaDeclarationSymbol? = getContainingSymbol(s) as? KaDeclarationSymbol

    /** The source module for source symbols, the library module for library ones. */
    fun getContainingModule(s: KaSymbol): KaModule = when (s.origin) {
        KaSymbolOrigin.LIBRARY, KaSymbolOrigin.JAVA_LIBRARY -> libraryModule
        KaSymbolOrigin.SUBSTITUTION_OVERRIDE, KaSymbolOrigin.INTERSECTION_OVERRIDE, KaSymbolOrigin.DELEGATED,
        KaSymbolOrigin.JAVA_SYNTHETIC_PROPERTY ->
            getContainingSymbol(s)?.let(::getContainingModule) ?: module
        else -> module
    }

    /** None: the expect declarations are the module's own, and the Analysis API looks for them in the modules it depends on. */
    fun getExpectsForActual(s: KaDeclarationSymbol): List<KaDeclarationSymbol> = emptyList()

    fun getDirectlyOverriddenSymbols(s: KaCallableSymbol): Sequence<KaCallableSymbol> = round.directlyOverridden(s).asSequence()
    fun getAllOverriddenSymbols(s: KaCallableSymbol): Sequence<KaCallableSymbol> = round.allOverridden(s).asSequence()
    fun getIntersectionOverriddenSymbols(s: KaCallableSymbol): List<KaCallableSymbol> =
        (s as? KcFakeOverride)?.intersected.orEmpty()
    fun getFakeOverrideOriginal(s: KaCallableSymbol): KaCallableSymbol = fakeOverrideOriginal(s)
    fun isSubClassOf(sub: KaClassSymbol, sup: KaClassSymbol): Boolean = round.relations.isSubClass(sub, sup)
    fun isDirectSubClassOf(sub: KaClassSymbol, sup: KaClassSymbol): Boolean = round.relations.isDirectSubClass(sub, sup)

    /** The source classes that directly extend sealed class [s], in source order. */
    fun getSealedClassInheritors(s: KaNamedClassSymbol): List<KaNamedClassSymbol> {
        if (s is KcClassSymbol && s.info.origin == KaSymbolOrigin.LIBRARY) {
            return s.info.decl.inheritors.mapNotNull { round.libraryClass(ClassId.fromString(it)) }
        }
        val out = ArrayList<KaNamedClassSymbol>()
        fun walk(ds: List<KaDeclarationSymbol>) {
            for (d in ds) if (d is KcClassSymbol) {
                if (d !== s && round.relations.isDirectSubClass(d, s)) out += d
                walk(d.members)
            }
        }
        for (f in round.fileSymbols) walk(f.declarations)
        return out
    }

    // KaVisibilityChecker
    /** Whether [s] is visible in [cls]: a private member only in its own class. */
    fun isVisibleInClass(s: KaCallableSymbol, cls: KaClassSymbol): Boolean =
        s.visibility != KaSymbolVisibility.PRIVATE || getContainingSymbol(fakeOverrideOriginal(s)) == cls

    // KaSubstitutorProvider and KaSignatureSubstitutor
    fun createSubstitutor(map: Map<KaTypeParameterSymbol, KaType>): KaSubstitutor = round.relations.substitutor(map)
    fun createInheritanceTypeSubstitutor(sub: KaClassSymbol, sup: KaClassSymbol): KaSubstitutor? =
        round.relations.inheritanceSubstitutor(sub, sup)
    fun substitute(s: KaCallableSymbol, sub: KaSubstitutor): KaCallableSignature<KaCallableSymbol> =
        round.relations.signature(s).substitute(sub)
    fun substitute(s: KaFunctionSymbol, sub: KaSubstitutor): KaFunctionSignature<KaFunctionSymbol> =
        round.relations.functionSignature(s).substitute(sub)
    fun substitute(s: KaVariableSymbol, sub: KaSubstitutor): KaVariableSignature<KaVariableSymbol> =
        round.relations.variableSignature(s).substitute(sub)
    fun asSignature(s: KaCallableSymbol): KaCallableSignature<KaCallableSymbol> = round.relations.signature(s)
    fun asSignature(s: KaFunctionSymbol): KaFunctionSignature<KaFunctionSymbol> = round.relations.functionSignature(s)
    fun asSignature(s: KaVariableSymbol): KaVariableSignature<KaVariableSymbol> = round.relations.variableSignature(s)
    private fun packageOf(s: KaSymbol): FqName =
        (s.psi?.containingFile as? org.jetbrains.kotlin.psi.KtFile)?.packageFqName ?: FqName.ROOT
    fun getContainingFile(s: KaSymbol): KaFileSymbol? {
        var cur: KaSymbol? = s
        while (cur != null && cur !is KaFileSymbol) {
            cur = when (cur) {
                is KcClassSymbol -> cur.info.parent
                is KcFunctionSymbol -> cur.info.parent
                is KcPropertySymbol -> cur.info.parent
                is KcJavaAnnotationPropertySymbol -> cur.info.parent
                is KcTypeAliasSymbol -> cur.info.parent
                else -> getContainingSymbol(cur)
            }
        }
        return cur as KaFileSymbol?
    }

    // KaTypeProvider
    fun getType(ref: KtTypeReference): KaType {
        // A vararg parameter's type reference, String in vararg s: String,
        // is its array's type, Array<out String>, as FIR resolves it: in a
        // linter's session (KSP reads the parameter's symbol).
        val p = ref.parent as? KtParameter
        if (lint != null && p != null && p.isVarArg && p.typeReference == ref) return varargArrayType(writtenType(ref))
        return writtenType(ref)
    }

    /** The type [ref] names, as written. */
    private fun writtenType(ref: KtTypeReference): KaType {
        round.reach(ref)
        val entry = (ref.parent as? KtConstructorCalleeExpression)?.parent as? KtAnnotationEntry
        if (entry != null) {
            // An annotation of an expression, @Suppress("x") { }, which the model doesn't keep: as the facts type it.
            val id = round.annotationClasses[entry] ?: return lint?.let { lintTypeOfRef(it, ref) } ?: KcErrorType(round, ref.text)
            // The type arguments written, @A<String>, as the model has them.
            val args = (ref.typeElement as? KtUserType)?.typeArguments.orEmpty().map { p ->
                val t = p.typeReference?.let(round::typeOf) ?: return@map KcStarProjection(round.token)
                val v = when (p.projectionKind) {
                    KtProjectionKind.IN -> org.jetbrains.kotlin.types.Variance.IN_VARIANCE
                    KtProjectionKind.OUT -> org.jetbrains.kotlin.types.Variance.OUT_VARIANCE
                    else -> org.jetbrains.kotlin.types.Variance.INVARIANT
                }
                KcTypeArgument(t, v, round.token)
            }
            // Written as a typealias, @Alias: its expansion, abbreviated by it.
            round.annotationAliases[entry]?.let { return round.expand(KcClassType(round, it, args, isAlias = true)) }
            return KcClassType(round, id, args)
        }
        round.typeOf(ref)?.let { return it }
        // A type written in code, as the facts have it.
        if (lint != null) return lintTypeOfRef(lint, ref) ?: KcErrorType(round, ref.text)
        // An argument of a type kc couldn't resolve, which has no arguments: KS<NotExist>.
        val outer = com.intellij.psi.util.PsiTreeUtil.getParentOfType(ref, KtTypeReference::class.java)
        if (outer != null && round.typeOf(outer) is KcErrorType) return KcErrorType(round, ref.text)
        unsupported("type of ${ref.text}: not a declaration's type")
    }

    // KaTypeInformationProvider
    /**
     * kc expands type aliases in every type it reports, but the
     * abbreviations KSP takes of them (`abbreviationOrSelf`) are typealias
     * types.
     */
    fun getFullyExpandedType(type: KaType): KaType = round.expand(type)

    // KaJavaInteroperabilityComponent.
    private val jvmTypes by lazy(LazyThreadSafetyMode.PUBLICATION) { KcJvmTypes(round) }
    fun mapToJvmTypeDescriptor(type: KaType): String = jvmTypes.descriptor(type)
    fun mapToJvmType(type: KaType, mode: TypeMappingMode): Type = Type.getType(jvmTypes.descriptor(type))
    fun isPrimitiveBacked(type: KaType): Boolean = jvmTypes.descriptor(type).length == 1
    fun getExpandedSymbol(type: KaType): KaClassSymbol? = when (val type = round.expand(type)) {
        is KaClassType -> type.symbol as? KaClassSymbol
        is KcFlexibleType -> getExpandedSymbol(type.lowerBound)
        else -> null
    }
    fun isMarkedNullable(type: KaType): Boolean = base(type).marked
    fun isNullable(type: KaType): Boolean = round.relations.isNullable(type)
    // FIR's error type that names no class, as an unresolved or ambiguous
    // call's, has flexible nullability too: it can be null, but detekt's
    // isNullable(shouldConsiderPlatformTypeAsNullable = false) is false.
    fun hasFlexibleNullability(type: KaType): Boolean =
        type is KcFlexibleType && isMarkedNullable(type.upperBound) && !isMarkedNullable(type.lowerBound) ||
            type is KcMissingType && !type.marked
    /** Whether [type] is kotlin.Any, nullable or not: the Analysis API's isClassType(Any), which a flexible type isn't. */
    fun isAnyType(type: KaType): Boolean = round.expand(type).let { it is KcClassType && it.classId == ANY }

    // KaBuiltinTypesProvider
    fun getBuiltinTypes(): org.jetbrains.kotlin.analysis.api.components.KaBuiltinTypes = builtins
    private val builtins by lazy(LazyThreadSafetyMode.PUBLICATION) { KcBuiltinTypes(round) }

    // KaTypeCreator
    fun withNullability(type: KaType, isMarkedNullable: Boolean): KaType = base(type).withNullability(isMarkedNullable)
    fun lowerBoundIfFlexible(type: KaType): KaType = (type as? KcFlexibleType)?.lowerBound ?: type
    fun upperBoundIfFlexible(type: KaType): KaType = (type as? KcFlexibleType)?.upperBound ?: type
    /** An error type for a class that doesn't exist, as in FIR: KSP's unresolved Java annotations. */
    fun buildClassType(classId: ClassId, init: Function1<Any?, Unit>): KaType {
        val b = KcClassTypeBuilder(round.token).also { init(it) }
        if (!classId.isLocal && findClassLike(classId) == null) return KcErrorType(round, classId.relativeClassName.asString())
        return b.build(round, classId)
    }
    fun buildClassType(symbol: KaClassLikeSymbol, init: Function1<Any?, Unit>): KaType {
        val b = KcClassTypeBuilder(round.token).also { init(it) }
        return if (symbol is KaTypeAliasSymbol && symbol.classId != null) b.build(round, symbol)
        else symbol.classId?.let { b.build(round, it) } ?: b.build(round, symbol, packageOf(symbol))
    }

    fun buildTypeParameterType(symbol: KaTypeParameterSymbol, init: Function1<Any?, Unit>): KaType {
        val b = KcTypeParameterTypeBuilder(round.token).also { init(it) }
        return KcTypeParameterType(round, symbol.name, symbol, b.isMarkedNullable)
    }

    // KaJavaInteroperabilityComponent: a Java class or type parameter type,
    // as a platform type; arrays and primitives aren't asked for yet.
    fun asKaType(type: com.intellij.psi.PsiType, useSitePosition: PsiElement): KaType? {
        val ct = type as? com.intellij.psi.PsiClassType ?: return null
        val lower: KaType = when (val target = ct.resolve()) {
            null -> return KcErrorType(round, ct.className)
            is com.intellij.psi.PsiTypeParameter -> {
                val sym = round.byPsi[target] as? KaTypeParameterSymbol ?: return null
                KcTypeParameterType(round, sym.name, sym, false)
            }
            else -> KcClassType(round, javaClassId(target) ?: return null)
        }
        return KcFlexibleType(round, lower, base(lower).withNullability(true))
    }

    private fun javaClassId(c: com.intellij.psi.PsiClass): ClassId? {
        val names = ArrayList<String>()
        var cur: com.intellij.psi.PsiClass? = c
        var top = c
        while (cur != null) {
            names += cur.name ?: return null
            top = cur
            cur = cur.containingClass
        }
        val pkg = (top.containingFile as? com.intellij.psi.PsiJavaFile)?.packageName
            ?: top.qualifiedName?.substringBeforeLast('.', "") ?: ""
        return ClassId(FqName(pkg), FqName.fromSegments(names.reversed()), false)
    }

    // KaDiagnosticProvider
    /**
     * The errors kc found in [file]; its notes of features it doesn't
     * support aren't errors in the file. A linter (detekt's
     * `ValidateClasspath`) logs and counts them as it does FIR's.
     */
    fun collectDiagnostics(file: KtFile, filter: KaDiagnosticCheckerFilter): Collection<KaDiagnosticWithPsi<*>> {
        val path = file.virtualFile?.path?.let { java.io.File(it).canonicalPath } ?: return emptyList()
        return round.diagnostics.filter { it.feature.isEmpty() && java.io.File(it.path).canonicalPath == path }
            .map { KcDiagnosticWithPsi(it, file, round.token) }
    }

    // KaTypeRelationChecker
    fun getDirectSupertypes(type: KaType): Sequence<KaType> = directSupertypes(type, true)
    fun directSupertypes(type: KaType, shouldApproximate: Boolean): Sequence<KaType> =
        round.relations.directSupertypes(type).asSequence()
    fun semanticallyEquals(a: KaType, b: KaType, policy: KaSubtypingErrorTypePolicy): Boolean =
        round.relations.equal(a, b, policy == KaSubtypingErrorTypePolicy.LENIENT)
    fun isSubtypeOf(a: KaType, b: KaType, policy: KaSubtypingErrorTypePolicy): Boolean =
        round.relations.isSubtype(a, b, policy == KaSubtypingErrorTypePolicy.LENIENT)
    fun isSubtypeOf(a: KaType, id: ClassId, policy: KaSubtypingErrorTypePolicy): Boolean =
        round.relations.isSubtype(a, id, policy == KaSubtypingErrorTypePolicy.LENIENT)
    fun isSubtypeOf(a: KaType, s: KaClassLikeSymbol, policy: KaSubtypingErrorTypePolicy): Boolean =
        s.classId?.let { round.relations.isSubtype(a, it, policy == KaSubtypingErrorTypePolicy.LENIENT) } ?: false

    // The members a linter needs: what kc resolved in the code
    // (KcLint's facts). They are KcLintAnalysis's; KSP has no facts.

    private val linted: KcLintAnalysis by lazy(LazyThreadSafetyMode.PUBLICATION) { KcLintAnalysis(this, lint ?: unsupported("the code's facts: not a linter's session")) }

    // KaExpressionTypeProvider
    fun getExpressionType(e: KtExpression): KaType? = linted.expressionType(e)
    fun getReturnType(d: KtDeclaration): KaType = (d as? org.jetbrains.kotlin.psi.KtCallableDeclaration)?.let { lint?.inferredErrorType(it) } ?: when (val sym = getSymbol(d)) {
        // A vararg parameter's symbol has the element type, and its
        // declaration the array's, as kotlinc types it in the function:
        // Array<out String> for vararg s: String, IntArray for an Int.
        is KaCallableSymbol -> if (d is KtParameter && d.isVarArg) varargArrayType(sym.returnType) else sym.returnType
        else -> KcErrorType(round, "return type of ${d.name}")
    }

    /** The type of a vararg parameter whose elements are [element]s. */
    private fun varargArrayType(element: KaType): KaType {
        val c = element as? KaClassType
        if (c != null && !isMarkedNullable(c) && c.typeArguments.isEmpty() && c.classId.asFqNameString() in varargPrimitives) {
            return KcClassType(round, ClassId.fromString(c.classId.asString() + "Array"), emptyList(), false)
        }
        return KcClassType(round, ARRAY, listOf(KcTypeArgument(element, Variance.OUT_VARIANCE, round.token)), false)
    }
    /**
     * What [e] is expected to be: for an argument of a call, the type of
     * the parameter it is passed as, block's suspend CoroutineScope.() -> Unit
     * in launch { }. kc answers nothing else.
     */
    fun getExpectedType(e: PsiElement): KaType? {
        val arg = (e as? KtExpression)?.parent as? KtValueArgument
            ?: return KcMissing.miss("KaSession.expectedType", null)
        val call = PsiTreeUtil.getParentOfType(arg, KtCallElement::class.java, true)
            ?: return KcMissing.miss("KaSession.expectedType", null)
        val c = (linted.resolveToCall(call) as? org.jetbrains.kotlin.analysis.api.resolution.KaSuccessCallInfo)?.call
            as? org.jetbrains.kotlin.analysis.api.resolution.KaFunctionCall<*>
        return c?.valueArgumentMapping?.get(e)?.returnType
    }
    fun isUsedAsExpression(e: KtExpression): Boolean = linted.isUsedAsExpression(e)
    fun computeMissingCases(e: KtWhenExpression): List<org.jetbrains.kotlin.diagnostics.WhenMissingCase> = linted.missingCases(e)

    // KaResolver
    fun resolveToCall(e: KtElement): org.jetbrains.kotlin.analysis.api.resolution.KaCallInfo? = linted.resolveToCall(e)
    fun resolveCall(e: org.jetbrains.kotlin.resolution.KtResolvableCall): org.jetbrains.kotlin.analysis.api.resolution.KaSingleOrMultiCall? =
        (e as? KtElement)?.let(linted::call) as? org.jetbrains.kotlin.analysis.api.resolution.KaSingleOrMultiCall
    fun resolveCall(e: KtPropertyDelegate): org.jetbrains.kotlin.analysis.api.resolution.KaDelegatedPropertyCall? =
        if (lint != null) linted.delegatedPropertyCall(e) else KcMissing.miss("KaSession.resolveCall(KtPropertyDelegate)", null)
    fun resolveSymbol(e: KtNameReferenceExpression): KaDeclarationSymbol? = linted.referenced(e) as? KaDeclarationSymbol
    fun resolveSymbol(e: org.jetbrains.kotlin.resolution.KtResolvable): KaSymbol? = linted.resolveSymbol(e)
    fun resolveSymbols(e: org.jetbrains.kotlin.resolution.KtResolvable): Collection<KaSymbol> = when (e) {
        // A for loop's: the iterator(), hasNext() and next() it calls, as its KtForLoopInReference's.
        is KtForExpression -> linted.loopOperators(e)
        // A property delegate's: the getValue, setValue and provideDelegate its property calls.
        is KtPropertyDelegate -> linted.delegateOperators(e)
        else -> listOfNotNull(resolveSymbol(e))
    }
    fun resolveToSymbol(r: org.jetbrains.kotlin.idea.references.KtReference): KaSymbol? = when (r) {
        is org.jetbrains.kotlin.idea.references.KtSimpleNameReference -> linted.referenced(r.expression)
        // A call's invoke reference resolves only when the call is an
        // implicit invoke operator call: f() for a value f of a function
        // type, or of a type with an operator invoke.
        is org.jetbrains.kotlin.idea.references.KtInvokeFunctionReference -> calledSymbol(r.element)?.takeIf { s ->
            s is org.jetbrains.kotlin.analysis.api.symbols.KaNamedFunctionSymbol && s.name.asString() == "invoke" &&
                (r.element.calleeExpression as? KtSimpleNameExpression)?.getReferencedName() != "invoke"
        }
        is org.jetbrains.kotlin.idea.references.KtArrayAccessReference -> calledSymbol(r.element)
        is org.jetbrains.kotlin.idea.references.KtForLoopInReference -> linted.loopOperators(r.element).singleOrNull()
        else -> KcMissing.miss("KaSession.resolveToSymbol(${r.javaClass.simpleName})", null)
    }

    private fun calledSymbol(e: KtElement): KaSymbol? =
        ((linted.resolveToCall(e) as? org.jetbrains.kotlin.analysis.api.resolution.KaSuccessCallInfo)?.call
            as? org.jetbrains.kotlin.analysis.api.resolution.KaCallableMemberCall<*, *>)?.partiallyAppliedSymbol?.signature?.symbol
    fun resolveToSymbols(r: org.jetbrains.kotlin.idea.references.KtReference): Collection<KaSymbol> = when (r) {
        // A for loop's: the iterator(), hasNext() and next() it calls.
        is org.jetbrains.kotlin.idea.references.KtForLoopInReference -> linted.loopOperators(r.element)
        else -> listOfNotNull(resolveToSymbol(r))
    }

    // KaTypeInformationProvider and KaTypeProvider
    fun isUnitType(t: KaType) = linted.isClass(t, "kotlin.Unit")
    fun isIntType(t: KaType) = linted.isClass(t, "kotlin.Int")
    fun isLongType(t: KaType) = linted.isClass(t, "kotlin.Long")
    fun isCharType(t: KaType) = linted.isClass(t, "kotlin.Char")
    fun isBooleanType(t: KaType) = linted.isClass(t, "kotlin.Boolean")
    fun isStringType(t: KaType) = linted.isClass(t, "kotlin.String")
    fun isNothingType(t: KaType) = linted.isClass(t, "kotlin.Nothing")
    fun isClassType(t: KaType, id: ClassId) = linted.classFq(t) == id.asFqNameString()
    fun isPrimitive(t: KaType) = linted.classFq(t) in KcLintAnalysis.primitives && !isMarkedNullable(t)
    fun getHasFlexibleNullability(t: KaType) = t is KcFlexibleType || t is KcMissingType && !t.marked
    fun isSuspendFunctionType(t: KaType) = linted.classFq(t)?.startsWith("kotlin.coroutines.SuspendFunction") == true
    fun isFunctionType(t: KaType) = linted.classFq(t)?.matches(KcLintAnalysis.functionClass) == true
    fun isFunctionalInterface(t: KaType): Boolean = linted.isFunctionalInterface(t)
    fun isArrayOrPrimitiveArray(t: KaType) =
        linted.classFq(t)?.let { it == "kotlin.Array" || it in KcLintAnalysis.primitiveArrays } == true
    fun getArrayElementType(t: KaType): KaType? = linted.arrayElementType(t)
    fun getAllSupertypes(t: KaType): Sequence<KaType> = allSupertypes(t, false)
    // The session's member, which the context-parameter `allSupertypes` calls through KaInternals.
    fun allSupertypes(t: KaType, shouldApproximate: Boolean): Sequence<KaType> = linted.allSupertypes(t)
    fun getAllSupertypes(t: KaType, shouldApproximate: Boolean): Sequence<KaType> = allSupertypes(t, shouldApproximate)
    fun getDirectSupertypes(t: KaType, shouldApproximate: Boolean): Sequence<KaType> = directSupertypes(t, shouldApproximate)
    fun getDefaultType(c: KaClassifierSymbol): KaType = linted.defaultType(c)
    fun getSymbol(t: KaType): KaClassLikeSymbol? = (round.expand(t).let { (it as? KcFlexibleType)?.lowerBound ?: it } as? KaClassType)?.symbol

    // KaTypeRelationChecker
    fun isClassSubtypeOf(a: KaType, id: ClassId, policy: KaSubtypingErrorTypePolicy): Boolean =
        round.relations.isSubtype(a, id, policy == KaSubtypingErrorTypePolicy.LENIENT)

    // KaDiagnosticProvider: a linter's session reports kc's errors itself,
    // and the warnings the facts tell on an element.
    fun directDiagnostics(e: KtElement, filter: KaDiagnosticCheckerFilter): Collection<KaDiagnosticWithPsi<*>> = linted.directDiagnostics(e)

    // KaSymbolInformationProvider
    fun isPublicApi(sym: KaDeclarationSymbol): Boolean = linted.isPublicApi(sym)
    fun getAnnotationApplicableTargets(c: KaClassSymbol): Set<org.jetbrains.kotlin.descriptors.annotations.KotlinTarget>? =
        KcMissing.miss("KaSession.annotationApplicableTargets", null)

    /**
     * The targets annotation class [c] applies to, as FIR's: those its
     * Kotlin @Target or Java @Target names (a Java ElementType as the
     * Kotlin target it maps to), or Kotlin's default targets without one;
     * null for a class that isn't an annotation class.
     */
    @OptIn(KaExperimentalApi::class)
    fun getApplicableAnnotationTargets(c: KaClassSymbol): Set<KaAnnotationTarget>? {
        if (c.classKind != KaClassKind.ANNOTATION_CLASS) return null
        val kotlinTarget = c.annotations.firstOrNull { it.classId == KOTLIN_TARGET }
        val javaTarget = if (kotlinTarget == null) c.annotations.firstOrNull { it.classId == JAVA_TARGET } else null
        val target = kotlinTarget ?: javaTarget ?: return DEFAULT_ANNOTATION_TARGETS.mapNotNullTo(LinkedHashSet(), ::annotationTarget)
        fun entries(v: KaAnnotationValue): List<String> = when (v) {
            is KaAnnotationValue.ArrayValue -> v.values.flatMap(::entries)
            is KaAnnotationValue.EnumEntryValue -> listOfNotNull(v.callableId?.callableName?.asString())
            else -> emptyList()
        }
        val names = target.arguments.flatMap { entries(it.expression) }
        return names.mapNotNullTo(LinkedHashSet()) { n ->
            if (javaTarget != null) JAVA_ELEMENT_TYPES[n]?.let(::annotationTarget) else annotationTarget(n)
        }
    }

    // KaScopeProvider: scope contexts, from PSI.
    fun scopeContext(file: KtFile, position: KtElement): org.jetbrains.kotlin.analysis.api.components.KaScopeContext =
        linted.scopeContext(file, position)
    fun asCompositeScope(scopes: List<KaScope>): KaScope = KcScope(scopes.flatMap { it.declarations.toList() }, round.token)
    fun getImportingScopeContext(file: KtFile): org.jetbrains.kotlin.analysis.api.components.KaScopeContext =
        linted.importingScopeContext(file)

    // KaRenderer: a declaration as its PSI's text up to its body.
    fun render(sym: KaDeclarationSymbol, renderer: org.jetbrains.kotlin.analysis.api.renderer.declarations.KaDeclarationRenderer): String {
        val psi = sym.psi as? KtDeclaration ?: return (sym as? KaNamedFunctionSymbol)?.let(::renderFunction) ?: sym.toString()
        val body = (psi as? KtDeclarationWithBody)?.bodyExpression ?: (psi as? KtClassOrObject)?.body
        val text = if (body == null) psi.text else psi.text.substring(0, body.startOffsetInParent)
        return text.trim()
    }

    /**
     * A function that has no Kotlin source, a library's or a Java one's,
     * as FIR's source renderer with qualified names spells it: fun <T :
     * kotlin.CharSequence?> accept(value: T?). A platform type is its
     * nullable bound, and a Unit result is left out.
     */
    private fun renderFunction(f: KaNamedFunctionSymbol): String = buildString {
        append("fun ")
        if (f.typeParameters.isNotEmpty()) {
            append(
                f.typeParameters.joinToString(", ", "<", "> ") { p ->
                    val bound = p.upperBounds.firstOrNull()?.takeUnless { renderType(it) == "kotlin.Any?" }
                    p.name.asString() + bound?.let { " : " + renderType(it) }.orEmpty()
                }
            )
        }
        f.receiverParameter?.let { append(renderType(it.returnType)).append('.') }
        append(f.name.asString())
        append(f.valueParameters.joinToString(", ", "(", ")") { p -> (if (p.isVararg) "vararg " else "") + p.name.asString() + ": " + renderType(p.returnType) })
        val result = renderType(f.returnType)
        if (result != "kotlin.Unit") append(": ").append(result)
    }

    /** [t] with qualified names, a platform type as its nullable bound. */
    private fun renderType(t: KaType): String {
        val nullable = if (t is KcTypeBase && t.marked) "?" else ""
        return when (t) {
            is KcFlexibleType -> renderType(t.upperBound)
            is KcClassType, is KcFunctionType -> {
                val c = t as org.jetbrains.kotlin.analysis.api.types.KaClassType
                val args = if (c.typeArguments.isEmpty()) "" else c.typeArguments.joinToString(", ", "<", ">") { a ->
                    when (a) {
                        is org.jetbrains.kotlin.analysis.api.types.KaTypeArgumentWithVariance ->
                            (if (a.variance == org.jetbrains.kotlin.types.Variance.INVARIANT) "" else a.variance.label + " ") + renderType(a.type)
                        else -> "*"
                    }
                }
                c.classId.asFqNameString() + args + nullable
            }
            else -> t.toString()
        }
    }

    private fun base(type: KaType): KcTypeBase = type as? KcTypeBase ?: unsupported("type $type isn't kc's")

    private fun members(s: KaDeclarationContainerSymbol): List<KaDeclarationSymbol> =
        (s as? KcClassSymbol)?.let(round::declared) ?: (s as? KcEnumEntryInitializerSymbol)?.members ?: lint?.let { linted.members(s) } ?: unsupported("members of $s")

    /**
     * Whether a member belongs in the static scope: a nested class that
     * isn't inner, an enum entry, or a Java class's static member.
     */
    private fun isStatic(s: KaDeclarationSymbol) = isStaticMember(s)

    private fun noSymbol(e: PsiElement): Nothing = unsupported("no symbol for ${e.javaClass.simpleName} ${e.text.take(40)}")

    companion object {
        /** The method of [KcAnalysis] each of the session's members dispatches to, or [none]. */
        private val dispatch = ConcurrentHashMap<Method, Method>()
        private val none: Method = Any::class.java.getMethod("hashCode")

        private val ANY = ClassId.fromString("kotlin/Any")
        private val KOTLIN_TARGET = ClassId.fromString("kotlin/annotation/Target")
        private val JAVA_TARGET = ClassId.fromString("java/lang/annotation/Target")

        /** The targets of a Kotlin annotation class without @Target (KotlinTarget.DEFAULT_TARGET_SET). */
        private val DEFAULT_ANNOTATION_TARGETS = listOf(
            "CLASS", "PROPERTY", "FIELD", "LOCAL_VARIABLE", "VALUE_PARAMETER", "CONSTRUCTOR", "FUNCTION",
            "PROPERTY_GETTER", "PROPERTY_SETTER",
        )

        /** The Kotlin targets of Java's ElementTypes, as kotlinc maps a Java @Target. */
        private val JAVA_ELEMENT_TYPES = mapOf(
            "TYPE" to "CLASS", "ANNOTATION_TYPE" to "ANNOTATION_CLASS", "TYPE_PARAMETER" to "TYPE_PARAMETER",
            "FIELD" to "FIELD", "LOCAL_VARIABLE" to "LOCAL_VARIABLE", "PARAMETER" to "VALUE_PARAMETER",
            "CONSTRUCTOR" to "CONSTRUCTOR", "METHOD" to "FUNCTION", "TYPE_USE" to "TYPE",
        )

        /** The [KaAnnotationTarget] constant named [name], if there is one. */
        @OptIn(KaExperimentalApi::class)
        private fun annotationTarget(name: String): KaAnnotationTarget? =
            runCatching { KaAnnotationTarget::class.java.getField(name).get(null) as KaAnnotationTarget }.getOrNull()
        private val ARRAY = ClassId.fromString("kotlin/Array")

        /** The element types whose varargs are primitive arrays, IntArray, or unsigned ones, UIntArray. */
        private val varargPrimitives = (KcLintAnalysis.primitives + listOf("kotlin.UInt", "kotlin.ULong", "kotlin.UShort", "kotlin.UByte")).toSet()

        internal fun unsupported(what: String): Nothing = KcMissing.fail(what)

        /** The implementation behind a session made by [session]. */
        internal fun of(session: KaSession): KcAnalysis =
            (Proxy.getInvocationHandler(session) as Handler).analysis

        /**
         * A session answered by [analysis]: a proxy of [KaSession], and of
         * [KaInternals], whose components the Analysis API's context-parameter
         * functions call ([KcInternals]).
         */
        internal fun session(analysis: KcAnalysis): KaSession =
            Proxy.newProxyInstance(
                KaSession::class.java.classLoader,
                arrayOf(KaSession::class.java, KaInternals::class.java),
                Handler(analysis),
            ) as KaSession

        private class Handler(val analysis: KcAnalysis) : InvocationHandler {
            /** The session's [KaInternals] components, by type. */
            private val components = ConcurrentHashMap<Class<*>, Any>()

            override fun invoke(proxy: Any, method: Method, args: Array<out Any?>?): Any? {
                val a = args ?: emptyArray()
                if (KcStats.enabled) KcStats.count("KaSession." + method.name, null)
                when (method.name) {
                    "equals" -> if (a.size == 1 && method.parameterTypes[0] == Any::class.java) return proxy === a[0]
                    "hashCode" -> if (a.isEmpty()) return System.identityHashCode(proxy)
                    "toString" -> if (a.isEmpty()) return "KcSession"
                }
                if (KcInternals.isComponent(method)) return KcInternals.component(proxy as KaSession, method, components)
                // A member kc doesn't implement is cached as [none], so that
                // it isn't looked for again on every call.
                val found = dispatch[method] ?: (implementation(method) ?: none).let { dispatch.putIfAbsent(method, it) ?: it }
                val impl = found.takeIf { it !== none }
                try {
                    return when {
                        impl != null -> impl.invoke(analysis, *a)
                        method.isDefault -> InvocationHandler.invokeDefault(proxy, method, *a)
                        else -> missing(method)
                    }
                } catch (e: InvocationTargetException) {
                    throw e.targetException
                }
            }

            /** A member kc doesn't answer: its empty value in lenient mode ([KcMissing]); otherwise it throws. */
            private fun missing(m: Method): Any? =
                KcInternals.missing("KaSession.${m.name}(${m.parameterTypes.joinToString { it.simpleName }})", m.returnType)
        }

        /**
         * The method of this class [m] dispatches to: the one with the same
         * name and parameter types, or else the closest one whose parameter
         * types [m]'s are assignable to and whose return type is [m]'s.
         */
        private fun implementation(m: Method): Method? {
            try {
                return KcAnalysis::class.java.getMethod(m.name, *m.parameterTypes)
            } catch (_: NoSuchMethodException) {
            }
            return KcAnalysis::class.java.methods.filter { c ->
                c.name == m.name && c.parameterCount == m.parameterCount &&
                    c.parameterTypes.indices.all { i -> c.parameterTypes[i].isAssignableFrom(m.parameterTypes[i]) } &&
                    m.returnType.isAssignableFrom(c.returnType)
            }.minByOrNull { c -> c.parameterTypes.sumOf { p -> generateSequence<Class<*>>(p) { it.superclass }.count() } }
        }
    }
}

/** Hands out the current round's session for every `analyze` call. */
internal class KcSessionProvider(project: Project) : KaSessionProvider(project) {
    /** The session of the KSP run using the environment; none between runs. */
    @Volatile
    var session: KaSession? = null

    fun clear() {
        session = null
        lazySession = null
    }

    /** The session made on first use, if [session] isn't set: a linter's ([KcStandalone]). */
    @Volatile
    var lazySession: Lazy<KaSession>? = null

    private fun current(): KaSession = session ?: lazySession?.value ?: error("kc: no KSP run is using this environment")
    override fun getAnalysisSession(useSiteElement: PsiElement): KaSession = current()
    override fun getAnalysisSession(useSiteModule: KaModule): KaSession = current()
    override fun beforeEnteringAnalysis(session: KaSession, useSiteElement: PsiElement) = KcUseSite.enter(useSiteElement)
    override fun beforeEnteringAnalysis(session: KaSession, useSiteModule: KaModule) {}
    override fun afterLeavingAnalysis(session: KaSession, useSiteElement: PsiElement) = KcUseSite.leave()
    override fun afterLeavingAnalysis(session: KaSession, useSiteModule: KaModule) {}
    override fun handleAnalysisException(throwable: Throwable, session: KaSession, useSiteElement: PsiElement): Nothing =
        throw throwable
    override fun handleAnalysisException(throwable: Throwable, session: KaSession, useSiteModule: KaModule): Nothing =
        throw throwable
    override fun clearCaches() {}
}

/**
 * The use-site elements of the `analyze` calls running on each thread,
 * innermost last: their file's fragment decides what code there sees
 * ([KcFragments]).
 */
internal object KcUseSite {
    private val elements = ThreadLocal.withInitial { ArrayList<PsiElement>() }

    fun enter(e: PsiElement) {
        elements.get().add(e)
    }

    fun leave() {
        val l = elements.get()
        if (l.isNotEmpty()) l.removeAt(l.size - 1)
    }

    /** The path of the innermost use site's file, or null outside `analyze`. */
    fun path(): String? = elements.get().lastOrNull()?.containingFile?.virtualFile?.path
}

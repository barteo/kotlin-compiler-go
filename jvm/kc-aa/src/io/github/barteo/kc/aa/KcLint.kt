package io.github.barteo.kc.aa

import com.intellij.lang.ASTNode
import com.intellij.psi.PsiElement
import org.jetbrains.kotlin.analysis.api.annotations.KaAnnotationList
import org.jetbrains.kotlin.analysis.api.symbols.KaCallableSymbol
import org.jetbrains.kotlin.analysis.api.symbols.KaClassLikeSymbol
import org.jetbrains.kotlin.analysis.api.symbols.KaDeclarationSymbol
import org.jetbrains.kotlin.analysis.api.symbols.KaKotlinPropertySymbol
import org.jetbrains.kotlin.analysis.api.symbols.KaSymbol
import org.jetbrains.kotlin.analysis.api.symbols.KaTypeParameterSymbol
import org.jetbrains.kotlin.analysis.api.types.KaType
import org.jetbrains.kotlin.analysis.api.types.KaTypeProjection
import org.jetbrains.kotlin.name.ClassId
import org.jetbrains.kotlin.name.FqName
import org.jetbrains.kotlin.name.Name
import org.jetbrains.kotlin.analysis.api.symbols.KaValueParameterSymbol
import org.jetbrains.kotlin.psi.*
import org.jetbrains.kotlin.psi.psiUtil.containingClassOrObject
import org.jetbrains.kotlin.types.Variance
import java.util.IdentityHashMap
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CompletionException
import java.util.concurrent.ConcurrentHashMap

/**
 * The facts of a round's sources' code, for a linter: what kc
 * resolved in their bodies (libkc's OpKaFacts), keyed by psi node, read
 * file by file as they are first asked for. Their types become the round's
 * types ([KcClassType]...), and the declarations they name the round's
 * symbols: a source declaration's model symbol ([KcRound.byPsi]) where the
 * model has one, a library class's model class. What the model has no
 * symbol for, a local declaration in a nested block, a lambda, an
 * anonymous object, or a library callee kc resolved a call to, gets a
 * symbol of its own here ([KcLintSymbols.kt]), made from the facts and
 * the PSI.
 */
internal class KcLint(
    val round: KcRound,
    /** The model's Kotlin files, in the model's order, which the facts' file indexes count. */
    private val files: List<Pair<KcFile, KtFile>>,
    /**
     * Each file's facts, being decoded in the background, if the model has
     * facts. Errors in the sources don't stop them: each file's
     * [KcFileFacts.status] says how far its own go.
     */
    private val prefetched: List<CompletableFuture<KcFileFacts>>?,
) {
    /** Whether the model has facts at all; a file's own may still be missing ([status]). */
    val hasFacts: Boolean get() = prefetched != null

    /**
     * How far [file]'s facts go: [KcFileFacts.NONE] for a file without
     * them (a syntax error, a feature kc doesn't support, PSI that differs
     * from kc's tree, or a model without facts), [KcFileFacts.PARTIAL] for
     * one with errors, whose facts are what kc resolved despite them, and
     * [KcFileFacts.COMPLETE].
     */
    fun status(file: KtFile): Int = data(file)?.facts?.status ?: KcFileFacts.NONE

    /** Whether [file] has facts of its own: [status] isn't [KcFileFacts.NONE]. */
    fun hasFacts(file: KtFile): Boolean = status(file) != KcFileFacts.NONE

    val token get() = round.token
    val noAnnotations: KaAnnotationList by lazy(LazyThreadSafetyMode.PUBLICATION) { KcAnnotationList(emptyList(), round.token) }

    private val indexOf = IdentityHashMap<KtFile, Int>().also { m -> files.forEachIndexed { i, (_, f) -> m[f] = i } }

    /**
     * A file's facts and the join of its PSI with kc's psi nodes: [nodes]
     * by ID, the round's, and [ids], the ID of each node that has a fact.
     */
    inner class FileData(val nodes: Array<ASTNode>, val ids: KcNodeIndex, val facts: KcFileFacts?)

    private val data = arrayOfNulls<FileData>(files.size)
    private val locks = Array(files.size) { Any() }

    /** The symbols the facts read so far name, by ID. */
    private val syms = ConcurrentHashMap<Int, KcFSym>()

    fun data(file: KtFile): FileData? = indexOf[file]?.let(::data)

    fun data(i: Int): FileData? = data[i] ?: load(i)

    /** [data] the first time a file's is asked for: kept apart, so that the JIT inlines the lookup without it. */
    private fun load(i: Int): FileData {
        synchronized(locks[i]) {
            data[i]?.let { return it }
            val kf = files[i].first
            val tree = round.trees[i]
            val nodes = tree.nodes
            var facts: KcFileFacts? = null
            if (prefetched != null) {
                if (!tree.matches(kf)) {
                    System.err.println("kc: the PSI of ${kf.path} differs from kc's tree (${kf.nodes} nodes in kc, ${nodes.size - 1} in PSI), so it has no types")
                } else {
                    facts = try {
                        prefetched[i].join()
                    } catch (e: CompletionException) {
                        throw e.cause ?: e
                    }
                    facts.symbols.forEach { syms.putIfAbsent(it.id, it) }
                }
            }
            return FileData(nodes, KcNodeIndex(nodes, facts), facts).also { data[i] = it }
        }
    }

    /** The fact of [e]'s node, if kc has one. */
    fun fact(e: PsiElement?): KcFact? {
        KcStats.count("fact(element)", e)
        if (e == null) return null
        val file = e.containingFile as? KtFile ?: return null
        val d = data(file) ?: return null
        val f = d.ids[e.node].let { if (it == 0) null else d.facts?.get(it) }
        // kc doesn't know, which isn't that the node resolves to nothing
        // (KcFact.unresolved): -Dkc.trace counts these apart from the
        // members kc doesn't answer.
        if (f == null && KcStats.enabled && d.facts?.status == KcFileFacts.PARTIAL) KcStats.count("no fact in a file with errors", e)
        return f
    }

    fun psi(el: KcFElem?): PsiElement? {
        if (el == null) return null
        val d = data(el.file) ?: return null
        return d.nodes.getOrNull(el.node)?.psi
    }

    fun sym(id: Int): KcFSym? = if (id == 0) null else syms[id]

    // Types.

    val any: KaType by lazy(LazyThreadSafetyMode.PUBLICATION) { classType("kotlin/Any", false) }
    val unit: KaType by lazy(LazyThreadSafetyMode.PUBLICATION) { classType("kotlin/Unit", false) }

    fun classType(classId: String, nullable: Boolean, args: List<KaTypeProjection> = emptyList()): KcClassType =
        KcClassType(round, ClassId.fromString(classId), args, nullable)

    fun errorType(text: String): KaType = KcErrorType(round, text)

    /** The classes the facts say are functional interfaces (SAM). */
    private val samClasses: MutableSet<ClassId> = ConcurrentHashMap.newKeySet()

    fun isSam(id: ClassId) = id in samClasses

    /** The KaType of [t]; [nonNull] drops its nullability, as a smart cast does. */
    fun type(t: KcFType?, nonNull: Boolean = false): KaType {
        KcStats.count("type(KcFType)", t)
        if (t == null) return KcErrorType(round, "unresolved")
        if (t.error) return KcErrorType(round, t.name.ifEmpty { "unresolved" }, t.markedNullable)
        val cache = if (nonNull) nonNullTypes else types
        cache[t]?.let { return it }
        val made = makeType(t, nonNull)
        return cache.putIfAbsent(t, made) ?: made
    }

    /**
     * The KaTypes made of the facts' types, by type, for [type] without and
     * with nonNull. A file's types are interned, and rules ask for the same
     * few thousand hundreds of thousands of times. KaTypes are immutable,
     * so they are shared, along with what they compute lazily.
     */
    private val types = ConcurrentHashMap<KcFType, KaType>()
    private val nonNullTypes = ConcurrentHashMap<KcFType, KaType>()

    private fun makeType(t: KcFType, nonNull: Boolean): KaType {
        if (t.name.isEmpty()) return KcErrorType(round, "unresolved")
        if (t.parameter && t.owner == null && " & " in t.name) {
            // An intersection, A & B, which the facts name as a parameter:
            // a value of it isn't null, unless it is A? & B?.
            val p = KcTypeParameterType(round, Name.identifier(t.name), typeParameter(t), false)
            return if (t.markedNullable && !nonNull) p.withNullability(true) else KcDefinitelyNotNullType(round, p)
        }
        if (t.parameter) {
            val p = KcTypeParameterType(round, Name.identifier(t.name), typeParameter(t), t.markedNullable && !nonNull)
            return if (t.platform && !nonNull) KcFlexibleType(round, p.withNullability(false), p.withNullability(true)) else p
        }
        if (t.classId.isEmpty()) return KcErrorType(round, t.name)
        if (t.platform && !nonNull) {
            return KcFlexibleType(round, classTypeOf(t, false), classTypeOf(t, true))
        }
        return classTypeOf(t, t.markedNullable && !nonNull)
    }

    private fun classTypeOf(t: KcFType, nullable: Boolean): KaType {
        val args = t.args.map { a ->
            if (a.star) KcStarProjection(round.token) else KcTypeArgument(type(a), variance(a.projection), round.token)
        }
        val id = runCatching { ClassId.fromString(t.classId) }.getOrElse { ClassId.topLevel(FqName(t.name)) }
        if (t.sam) samClasses += id
        return if (KcTypeContext.isFunctionClass(t.classId)) KcFunctionType(round, id, args, nullable, t.receiver, 0)
        // An object expression's type: its class is the expression's.
        else if (t.owner != null) KcClassType(round, id, args, nullable, local = declarationSymbol(psi(t.owner)) as? KaClassLikeSymbol, localPsi = psi(t.owner))
        else KcClassType(round, id, args, nullable)
    }

    private fun typeParameter(t: KcFType): KaTypeParameterSymbol {
        val owner = psi(t.owner) as? KtTypeParameterListOwner
        val p = owner?.typeParameters?.firstOrNull { it.name == t.name }
        return declarationSymbol(p) as? KaTypeParameterSymbol ?: KcLibraryTypeParameterSymbol(round, Name.identifier(t.name))
    }

    private fun variance(p: Int) = when (p) {
        1 -> Variance.IN_VARIANCE
        2 -> Variance.OUT_VARIANCE
        else -> Variance.INVARIANT
    }

    // Symbols.

    private val bySource = ConcurrentHashMap<PsiElement, KaSymbol>()
    private val byKey = ConcurrentHashMap<String, KaSymbol>()

    /** The model's symbol of a source declaration, if it has one. */
    private fun modelSymbol(e: PsiElement): KaDeclarationSymbol? =
        round.symbolOf(e) as? KaDeclarationSymbol

    /**
     * The symbol of a declaration in the sources: the model's, or else one
     * made from its PSI and facts.
     */
    fun declarationSymbol(e: PsiElement?): KaDeclarationSymbol? {
        if (e == null) return null
        // The model has a function's local properties as properties, for
        // KSP; the Analysis API has them as local variables.
        if (!isLocalVariable(e)) modelSymbol(e)?.let { return it }
        bySource[e]?.let { return it as? KaDeclarationSymbol }
        val s: KaSymbol = when (e) {
            is KtClassOrObject ->
                if (e is KtObjectDeclaration && e.isObjectLiteral()) KcLintAnonymousObjectSymbol(this, e) else KcLintClassSymbol(this, e)
            is KtObjectLiteralExpression -> return declarationSymbol(e.objectDeclaration)
            // The facts name a catch clause as its parameter's declaration.
            is KtCatchClause -> return e.catchParameter?.let(::declarationSymbol)
            is KtNamedFunction ->
                if (e.nameIdentifier == null && e.isLocal) KcLintAnonymousFunctionSymbol(this, e) else KcLintFunctionSymbol(this, e)
            is KtFunctionLiteral -> KcLintAnonymousFunctionSymbol(this, e)
            is KtLambdaExpression -> return declarationSymbol(e.functionLiteral)
            is KtProperty -> if (e.isLocal) KcLintLocalVariableSymbol(this, e) else KcLintPropertySymbol(this, e)
            // A for loop's variable and a catch clause's parameter are local variables, as in FIR.
            is KtParameter ->
                if (e.isLoopParameter || e.parent?.parent is KtCatchClause) KcLintLocalVariableSymbol(this, e) else KcLintValueParameterSymbol(this, e)
            is KtDestructuringDeclarationEntry -> KcLintLocalVariableSymbol(this, e)
            is KtDestructuringDeclaration -> KcLintDestructuringSymbol(this, e)
            is KtConstructor<*> -> KcLintConstructorSymbol(this, e)
            is KtTypeParameter -> KcLintTypeParameterSymbol(this, e)
            is KtTypeAlias -> KcLintTypeAliasSymbol(this, e)
            is KtPropertyAccessor -> {
                return when (val p = declarationSymbol(e.property)) {
                    is KcLintPropertySymbol -> if (e.isGetter) p.getter else p.setter
                    is KaKotlinPropertySymbol -> if (e.isGetter) p.getter else p.setter
                    else -> null
                }
            }
            else -> return null
        }
        return (bySource.putIfAbsent(e, s) ?: s) as? KaDeclarationSymbol
    }

    /**
     * The symbol of the property [decl] declares, read at [at]. A primary
     * constructor's `val`/`var` parameter declares a property as well as
     * the parameter, which kc's symbol of the property stands for too: at
     * [at] the name reads the parameter where the constructor's parameters
     * are in scope ([seesConstructorParameters]), and the property
     * elsewhere, as kotlinc resolves it.
     */
    private fun sourcePropertySymbol(decl: PsiElement, at: PsiElement?): KaDeclarationSymbol? {
        val s = declarationSymbol(decl)
        if (decl !is KtParameter || !decl.hasValOrVar() || s !is KaValueParameterSymbol) return s
        if (at != null && seesConstructorParameters(at, decl)) return s
        return s.generatedPrimaryConstructorProperty ?: s
    }

    /**
     * Whether [at] is where the parameters of the primary constructor that
     * declares [param] are in scope: its class's property initializers and
     * delegates, init blocks and supertype list, and the defaults of the
     * parameters, through local functions and object literals but not
     * through a member function, an accessor or a nested class.
     */
    private fun seesConstructorParameters(at: PsiElement, param: KtParameter): Boolean {
        val ctor = param.parent?.parent as? KtPrimaryConstructor ?: return false
        val cls = ctor.getContainingClassOrObject()
        var child = at
        var p = at.parent
        // An object literal's members see what the literal's place sees.
        fun inLiteral(d: KtDeclaration) = (d.containingClassOrObject as? KtObjectDeclaration)?.isObjectLiteral() == true
        while (p != null && p !is KtFile) {
            when (p) {
                is KtAnonymousInitializer -> if (!inLiteral(p)) return p.containingDeclaration == cls
                is KtProperty -> if (!p.isLocal && !inLiteral(p)) {
                    return p.containingClassOrObject == cls && (child == p.initializer || child == p.delegate)
                }
                is KtSuperTypeList -> if (p.parent == cls) return true
                is KtParameter -> if (p.parent?.parent == ctor && child == p.defaultValue) return true
                is KtSecondaryConstructor -> return false
                is KtPropertyAccessor -> if (!inLiteral(p.property)) return false
                is KtNamedFunction -> if (!p.isLocal && !inLiteral(p)) return false
                is KtClassOrObject -> if (!(p is KtObjectDeclaration && p.isObjectLiteral())) return false
            }
            child = p
            p = p.parent
        }
        return false
    }

    /** The symbol kc's symbol [sym] stands for. */
    fun symbol(sym: KcFSym?): KaSymbol? {
        if (sym == null) return null
        psi(sym.declaration)?.let { decl -> declarationSymbol(decl)?.let { return it } }
        return when (sym.kind) {
            KcFSym.CLASS -> classSymbol(binaryClassId(sym.name))
            // A lambda's implicit it, which has no declaration.
            KcFSym.PARAMETER -> if (sym.name == "it") KcLintImplicitParameterSymbol(this, null, sym) else null
            KcFSym.PROPERTY -> keyed("p:${sym.qualifiedName}:${sym.owner}") { KcLintLibraryPropertySymbol(this, sym, null) }
            KcFSym.FUNCTION, KcFSym.CONSTRUCTOR ->
                keyed("f:${sym.qualifiedName}:${sym.owner}:${sym.type}") { KcLintLibraryFunctionSymbol(this, null, sym) }
            else -> null
        }
    }

    /** The symbol of a callee [call] calls. */
    fun callableSymbol(call: KcFCall, sym: KcFSym? = null): KaCallableSymbol {
        psi(call.declaration)?.let { decl ->
            (declarationSymbol(decl) as? KaCallableSymbol)?.let { return it }
            if (decl is KtClassOrObject && call.isConstructor) {
                // A class without a written primary constructor: the model's
                // implicit one, if it has it.
                (declarationSymbol(decl) as? KcClassSymbol)?.let { c ->
                    round.declared(c).firstOrNull { it is KcConstructorSymbol && it.isPrimary }?.let { return it as KaCallableSymbol }
                }
                return keyed("c:${call.name}:${call.params.size}") { KcLintLibraryConstructorSymbol(this, call, decl) }
            }
        }
        // The symbol answers from the call it is made of: its owner and
        // flags (Java, stable parameter names, ...) are part of the key, or
        // which call made it first, which depends on the order the rules
        // visit the files in, would decide them.
        val key = buildString {
            append(call.name).append('(')
            call.params.forEach { append(it.type).append(',') }
            append(')').append(call.declaredReceiver ?: "").append(' ').append(call.ownerClassId).append(' ').append(call.flags)
            if (sym != null) append(' ').append(sym.kind).append(sym.qualifiedName)
        }
        return keyed(key) {
            if (call.isConstructor) KcLintLibraryConstructorSymbol(this, call, null) else KcLintLibraryFunctionSymbol(this, call, sym)
        }
    }

    /** The symbol of a property read through accessor [getter], named [sym]. */
    fun propertySymbol(sym: KcFSym?, getter: KcFCall?, setter: KcFCall? = null, at: PsiElement? = null): KaCallableSymbol? {
        psi(sym?.declaration)?.let { decl -> (sourcePropertySymbol(decl, at) as? KaCallableSymbol)?.let { return it } }
        psi(getter?.declaration)?.let { decl -> (declarationSymbol(decl) as? KaCallableSymbol)?.let { return it } }
        if (sym == null && getter == null) return null
        // A Java getter read as a property, with no Kotlin property of the name.
        if (sym == null && getter != null && getter.fromJava && !getter.extension) {
            javaPropertyName(getter.simpleName)?.let { name ->
                return keyed("jp:${getter.ownerClassId}.$name") { KcLintSyntheticJavaPropertySymbol(this, name, getter, setter) }
            }
        }
        val name = sym?.qualifiedName?.takeIf { it.isNotEmpty() } ?: getter?.name ?: sym!!.name
        return keyed("p:$name:${sym?.owner}") { KcLintLibraryPropertySymbol(this, sym, getter, setter) }
    }

    /** The name of the property Java getter [getter] makes, as FIR's: getFoo's foo, isFoo's isFoo; null for no getter's name. */
    private fun javaPropertyName(getter: String): Name? = when {
        getter.length > 2 && getter.startsWith("is") && !getter[2].isLowerCase() -> Name.identifier(getter)
        getter.length > 3 && getter.startsWith("get") && !getter[3].isLowerCase() -> Name.identifier(decapitalizeSmart(getter.substring(3)))
        else -> null
    }

    /** The symbol of the class [id] names: the round's. */
    fun classSymbol(id: ClassId): KaClassLikeSymbol = round.classSymbol(id)

    /** The source class [id] names, if the sources have it. */
    fun sourceClass(id: ClassId): KtClassOrObject? = round.classes[id]?.psi as? KtClassOrObject

    /** The top-level declarations of the sources in package [pkg]. */
    fun packageDeclarations(pkg: FqName): List<KtDeclaration> = byPackage[pkg].orEmpty()

    private val byPackage: Map<FqName, List<KtDeclaration>> by lazy(LazyThreadSafetyMode.PUBLICATION) {
        files.map { it.second }.groupBy { it.packageFqName }.mapValues { (_, fs) -> fs.flatMap { it.declarations } }
    }

    @Suppress("UNCHECKED_CAST")
    private fun <T : KaSymbol> keyed(key: String, make: () -> T): T =
        (byKey[key] ?: make().let { byKey.putIfAbsent(key, it) ?: it }) as T

    companion object {
        /** The class id of a JVM binary name, a/b/C$D. */
        fun binaryClassId(name: String): ClassId {
            // The JVM class of a built-in type's companion, kotlin/jvm/internal/IntCompanionObject: kotlin/Int.Companion.
            name.removePrefix("kotlin/jvm/internal/").removeSuffix("CompanionObject").takeIf { it in BUILTIN_COMPANION_TYPES && name.endsWith("CompanionObject") }?.let {
                return ClassId(FqName("kotlin"), FqName("$it.Companion"), false)
            }
            val i = name.lastIndexOf('/')
            val pkg = if (i < 0) "" else name.substring(0, i).replace('/', '.')
            return ClassId(FqName(pkg), FqName(name.substring(i + 1).replace('$', '.')), false)
        }

        /** The built-in types whose companion objects are JVM classes of kotlin.jvm.internal, as kc's facts name them. */
        private val BUILTIN_COMPANION_TYPES = setOf("Int", "Long", "Short", "Byte", "Char", "Float", "Double", "Boolean", "String", "Enum")

        /** The class id of a dotted fully qualified name, as the conventions of class names split it. */
        fun fqClassId(fq: String): ClassId {
            val parts = fq.split('.')
            val first = parts.indexOfFirst { it.isNotEmpty() && it[0].isUpperCase() }.let { if (it < 0) parts.size - 1 else it }
            return ClassId(FqName.fromSegments(parts.subList(0, first)), FqName.fromSegments(parts.subList(first, parts.size)), false)
        }
    }
}

/** Whether [e] declares a local variable: a function's local property or a destructuring declaration's entry, which kc's model has as properties. */
internal fun isLocalVariable(e: PsiElement): Boolean = (e is KtProperty && e.isLocal) || e is KtDestructuringDeclarationEntry

/**
 * The preorder IDs of a file's nodes that have a fact, by node identity:
 * an open-addressed table, which holds a fraction of the file's nodes and no
 * boxed IDs, where an IdentityHashMap of every node took about 40 bytes a
 * node for the session's life.
 */
internal class KcNodeIndex(nodes: Array<ASTNode>, facts: KcFileFacts?) {
    private val keys: Array<ASTNode?>
    private val ids: IntArray
    private val mask: Int

    init {
        var n = 0
        if (facts != null) for (i in 1 until nodes.size) if (facts[i] != null) n++
        // A power of two at least twice the entries: probes stay short.
        val size = if (n == 0) 1 else Integer.highestOneBit(n * 2 - 1) shl 1
        keys = arrayOfNulls(size)
        ids = IntArray(size)
        mask = size - 1
        if (facts != null && n > 0) for (i in 1 until nodes.size) {
            if (facts[i] == null) continue
            var j = slot(nodes[i])
            while (keys[j] != null) j = (j + 1) and mask
            keys[j] = nodes[i]
            ids[j] = i
        }
    }

    private fun slot(n: ASTNode): Int {
        val h = System.identityHashCode(n)
        return (h xor (h ushr 16)) and mask
    }

    /** [n]'s ID, or 0 if it has no fact. */
    operator fun get(n: ASTNode): Int {
        var j = slot(n)
        while (true) {
            val k = keys[j] ?: return 0
            if (k === n) return ids[j]
            j = (j + 1) and mask
        }
    }
}

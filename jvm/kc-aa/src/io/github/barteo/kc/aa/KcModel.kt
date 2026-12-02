package io.github.barteo.kc.aa

import io.github.barteo.kc.KcNative
import io.github.barteo.kc.Wire

/**
 * The calls into libkc's Analysis API operations (Go's internal/kaops) and
 * the model they return. The layouts are documented in internal/kaops.
 */
internal object KcOps {
    const val OPEN = 10
    const val UPDATE = 11
    const val CLOSE = 12
    const val CLASS = 13
    const val PACKAGE = 14
    const val TRIM = 16
    const val FACTS = 17
    const val TREE = 18

    class Config(
        val jdkHome: String?,
        val moduleName: String,
        val jobs: Int,
        val classPath: List<String>,
        /** The entries of [classPath] whose internal declarations the module sees. */
        val friendPaths: List<String> = emptyList(),
        /** Whether kc reads no JDK; without one and without a JDK home, kc finds the JDK as it does by default. */
        val noJdk: Boolean = jdkHome == null,
        /** Whether the session's models have the facts of the sources' code ([facts]): a linter's, not KSP's. */
        val facts: Boolean = false,
        /** The module's -opt-in markers. */
        val optIns: List<String> = emptyList(),
        /** The module's -jvm-target, as kotlinc names it; null is 1.8. */
        val jvmTarget: String? = null,
        /** The module's -Xexplicit-api mode: disable, warning or strict; null is disable. */
        val explicitApi: String? = null,
        /** The module's multiplatform fragments: each one's name, roots and the names of those it refines. */
        val fragments: List<Triple<String, List<String>, List<String>>> = emptyList(),
    )

    /**
     * The facts of the file at [index] of model [model]'s files, which has
     * [nodes] psi nodes: none unless the model's session was opened with
     * [Config.facts]. Errors in the sources don't stop them: the file's
     * [KcFileFacts.status] says how far they go.
     */
    fun facts(model: Long, index: Int, nodes: Int): KcFileFacts =
        KcFileFacts.read(Wire.Reader(KcNative.call(FACTS, Wire.Writer().writeInt(model).writeUint(index.toLong()).message())), nodes)

    /** kc's parse of a Kotlin file's [text], as OpKaTree lays it out ([KcPsiBuilder]). */
    fun tree(text: String): ByteArray = KcNative.call(TREE, Wire.Writer().writeString(text).message())

    fun open(cfg: Config): Long {
        val w = Wire.Writer()
            .writeString(cfg.jdkHome ?: "")
            .writeBool(cfg.noJdk)
            .writeString(cfg.moduleName)
            .writeUint(cfg.jobs.toLong())
            .writeUint(cfg.classPath.size.toLong())
        cfg.classPath.forEach { w.writeString(it) }
        w.writeUint(cfg.friendPaths.size.toLong())
        cfg.friendPaths.forEach { w.writeString(it) }
        w.writeBool(cfg.facts).writeUint(cfg.optIns.size.toLong())
        cfg.optIns.forEach { w.writeString(it) }
        w.writeString(cfg.jvmTarget ?: "")
        w.writeString(cfg.explicitApi ?: "")
        w.writeUint(cfg.fragments.size.toLong())
        for ((name, roots, refines) in cfg.fragments) {
            w.writeString(name).writeUint(roots.size.toLong())
            roots.forEach { w.writeString(it) }
            w.writeUint(refines.size.toLong())
            refines.forEach { w.writeString(it) }
        }
        return held(Wire.Reader(KcNative.call(OPEN, w.message())).readInt())
    }

    /**
     * Has libkc close [handle] if this class loader is dropped while it
     * holds it, as a build tool drops a class loader whose environments
     * keep their rounds' models (KcEnvironments).
     */
    private fun held(handle: Long): Long {
        KcNative.atUnload(handle, CLOSE, Wire.Writer().writeInt(handle).message())
        return handle
    }

    /**
     * Checks [paths] in session [session] and returns their declarations,
     * or, if the check is one of [kept], only that (KcModel.same).
     * The model's handle, which [cls] reads library classes through, is
     * the caller's to [close].
     */
    fun update(session: Long, paths: List<String>, kept: Collection<Long> = emptyList()): KcModel {
        val w = Wire.Writer().writeInt(session).writeUint(paths.size.toLong())
        paths.forEach { w.writeString(it) }
        w.writeUint(kept.size.toLong())
        kept.forEach { w.writeUint(it) }
        val t = KcTimer()
        val r = Wire.Reader(KcNative.call(UPDATE, w.message()))
        t.mark("native")
        val model = held(r.readInt())
        try {
            val check = r.readUint()
            if (r.readBool()) {
                t.print("update same")
                return KcModel(model, emptyList(), emptyList(), check, same = true)
            }
            val files = List(r.readUint().toInt()) {
                KcFile(r.readString(), r.readString(), r.annotations(), r.decls(), r.lookups(), r.readUint().toInt(), r.readUint())
            }
            val diagnostics = List(r.readUint().toInt()) {
                KcDiagnostic(r.readString(), r.readUint().toInt(), r.readUint().toInt(), r.readString(), r.readString())
            }
            t.mark("decode")
            t.print("update")
            return KcModel(model, files, diagnostics, check)
        } catch (e: Throwable) {
            close(model)
            throw e
        }
    }

    /** The class-path class [classId] (a/b/Outer.Inner) as model [model] has it, or null. */
    fun cls(model: Long, classId: String): KcDecl? {
        val r = Wire.Reader(KcNative.call(CLASS, Wire.Writer().writeInt(model).writeString(classId).message()))
        return r.decls().singleOrNull()
    }

    /** The class-path package [fqName] (dotted) as model [model] has it, or null if there is none. */
    fun pkg(model: Long, fqName: String): KcPackage? {
        val r = Wire.Reader(KcNative.call(PACKAGE, Wire.Writer().writeInt(model).writeString(fqName).message()))
        val exists = r.readBool()
        val classes = List(r.readUint().toInt()) { r.readString() }
        val decls = r.decls()
        return if (exists) KcPackage(fqName, classes, decls) else null
    }

    fun close(handle: Long) {
        KcNative.cancelAtUnload(handle)
        KcNative.call(CLOSE, Wire.Writer().writeInt(handle).message())
    }

    /** Has libkc close the class paths no session or model uses, which it otherwise keeps for the next session. */
    fun trim() {
        KcNative.call(TRIM, Wire.Writer().message())
    }

    private fun Wire.Reader.annotations(): List<KcAnnotation> = List(readUint().toInt()) { annotation() }

    private fun Wire.Reader.lookups(): List<KcLookup> =
        List(readUint().toInt()) { KcLookup(readString(), readUint().toInt(), readString()) }

    private fun Wire.Reader.annotation(): KcAnnotation {
        val classId = readString()
        val node = readUint().toInt()
        val target = readString()
        val implied = readUint() == 1L
        val args = List(readUint().toInt()) { readString() to value()!! }
        val typeArgs = List(readUint().toInt()) { type() }
        return KcAnnotation(classId, node, target, implied, args, typeArgs, readString())
    }

    private fun Wire.Reader.value(): KcValue? {
        val kind = readUint().toInt()
        if (kind == 0) return null
        val node = readUint().toInt()
        return when (kind) {
            KcValue.CONST -> when (val c = readUint().toInt()) {
                KcValue.Const.NULL -> KcValue.Const(node, c, 0, 0.0, "")
                KcValue.Const.FLOAT, KcValue.Const.DOUBLE ->
                    KcValue.Const(node, c, 0, java.lang.Double.longBitsToDouble(readUint()), "")
                KcValue.Const.STRING -> KcValue.Const(node, c, 0, 0.0, readString())
                else -> KcValue.Const(node, c, readInt(), 0.0, "")
            }
            KcValue.ENUM -> KcValue.Enum(node, readString(), readString())
            KcValue.CLASS -> KcValue.ClassLit(node, type()!!)
            KcValue.ANNOTATION -> KcValue.Nested(node, annotation())
            KcValue.ARRAY -> KcValue.Array(node, List(readUint().toInt()) { value()!! })
            else -> KcValue.Unsupported(node)
        }
    }

    private fun Wire.Reader.decls(): List<KcDecl> =
        List(readUint().toInt()) {
            KcDecl(
                kind = readUint().toInt(),
                name = readString(),
                node = readUint().toInt(),
                classId = readString(),
                visibility = readUint().toInt(),
                modality = readUint().toInt(),
                flags = readUint().toLong(),
                variance = readUint().toInt(),
                type = type(),
                receiver = type(),
                supertypes = List(readUint().toInt()) { type()!! },
                bounds = List(readUint().toInt()) { type()!! },
                annotations = annotations(),
                typeParams = decls(),
                params = decls(),
                members = decls(),
                default = value(),
                locals = decls(),
                module = readString(),
                inheritors = List(readUint().toInt()) { readString() },
                fieldType = type(),
                contexts = decls(),
            )
        }

    private fun Wire.Reader.type(): KcType? {
        val kind = readUint().toInt()
        if (kind == 0) return null
        return KcType(
            kind = kind,
            classId = readString(),
            flags = readUint().toInt(),
            param = readUint().toInt(),
            name = readString(),
            contexts = readUint().toInt(),
            args = List(readUint().toInt()) { KcTypeArg(readUint().toInt(), type()) },
            abbrev = type(),
            annotations = annotations(),
        )
    }
}

/** The module's sources as one update saw them; Go's ka.Model. */
/**
 * The model of an update: its [handle], and its [check] (Go's Model.Check).
 * If [same], the update asked with a kept check and this is it again: the
 * model's files and diagnostics are left out, as they are that check's.
 */
internal class KcModel(
    val handle: Long,
    val files: List<KcFile>,
    val diagnostics: List<KcDiagnostic>,
    val check: Long = 0,
    val same: Boolean = false,
)

/** An error in the sources; Go's ka.Diagnostic. */
internal class KcDiagnostic(val path: String, val line: Int, val col: Int, val message: String, val feature: String) {
    override fun toString() = "$path:$line:$col: " + (if (feature.isEmpty()) "" else "unsupported: $feature: ") + message
}

/** Diagnostic [d] of [file], at the leaf there: what `collectDiagnostics` reports. */
internal class KcDiagnosticWithPsi(
    private val d: KcDiagnostic,
    file: org.jetbrains.kotlin.psi.KtFile,
    private val lifetime: org.jetbrains.kotlin.analysis.api.lifetime.KaLifetimeToken,
) : org.jetbrains.kotlin.analysis.api.diagnostics.KaDiagnosticWithPsi<com.intellij.psi.PsiElement> {
    private val element: com.intellij.psi.PsiElement = file.findElementAt(offset(file.text)) ?: file
    override val isSuppressed: Boolean get() = false

    /** The offset of [d]'s line and column (1-based, the column in UTF-8 bytes) in [text]. */
    private fun offset(text: String): Int {
        var at = 0
        repeat(d.line - 1) {
            val nl = text.indexOf('\n', at)
            if (nl < 0) return text.length
            at = nl + 1
        }
        var bytes = d.col - 1
        while (bytes > 0 && at < text.length && text[at] != '\n') {
            val c = text[at]
            bytes -= when {
                c.code < 0x80 -> 1
                c.code < 0x800 -> 2
                Character.isHighSurrogate(c) -> { at++; 4 }
                else -> 3
            }
            at++
        }
        return at.coerceAtMost(text.length)
    }

    override val psi get() = element
    override val textRanges: Collection<com.intellij.openapi.util.TextRange> get() = listOf(element.textRange)
    override val diagnosticClass get() = KcDiagnosticWithPsi::class
    override val factoryName get() = "KC_ERROR"
    override val severity get() = org.jetbrains.kotlin.analysis.api.diagnostics.KaSeverity.ERROR
    override val defaultMessage get() = d.message
    override val token get() = lifetime
}

/**
 * A class-path package; Go's ka.Package: its top-level classes' class IDs,
 * and its top-level functions, properties (whose classId is their JVM
 * facade's) and type aliases.
 */
internal class KcPackage(val fqName: String, val classes: List<String>, val decls: List<KcDecl>)

/** A source file's declarations; Go's ka.File. */
internal class KcFile(
    val path: String,
    val packageName: String,
    val annotations: List<KcAnnotation>,
    val decls: List<KcDecl>,
    /** The names the file looks up, for incremental processing; Go's ka.File.Lookups. */
    val lookups: List<KcLookup>,
    /** The number of kc's psi nodes of the file, and the hash of their kinds ([KcKinds.hash]). */
    val nodes: Int = -1,
    val kinds: Long = 0,
)

/**
 * A name looked up in a package or a class, [scope] its qualified name;
 * Go's ka.Lookup. [kind] is [PACKAGE] or [CLASS].
 */
internal class KcLookup(val scope: String, val kind: Int, val name: String) {
    companion object {
        const val PACKAGE = 0
        const val CLASS = 1
    }
}

/**
 * A declaration; Go's ka.Decl. [node] is the declaration's psi node, a
 * preorder index into its file's tree, or 0 if it has none (a primary
 * constructor that isn't written).
 */
internal class KcDecl(
    val kind: Int,
    val name: String,
    val node: Int,
    val classId: String,
    val visibility: Int,
    val modality: Int,
    val flags: Long,
    val variance: Int,
    /** A callable's return type, a property's or parameter's type (a vararg's element type), a type alias's expansion. */
    val type: KcType?,
    val receiver: KcType?,
    val supertypes: List<KcType>,
    /** A type parameter's upper bounds, as written. */
    val bounds: List<KcType>,
    val annotations: List<KcAnnotation>,
    val typeParams: List<KcDecl>,
    val params: List<KcDecl>,
    val members: List<KcDecl>,
    /** An annotation class's constructor parameter's default value. */
    val default: KcValue? = null,
    /** The local declarations written directly in a function's, a constructor's or a property's accessors' bodies. */
    val locals: List<KcDecl> = emptyList(),
    /** A library Kotlin class's or top-level callable's module name; "" for "main". */
    val module: String = "",
    /** A library sealed class's direct subclasses' class IDs, from its metadata. */
    val inheritors: List<String> = emptyList(),
    /** The type of a source property's explicit backing field, if it narrows the property's. */
    val fieldType: KcType? = null,
    /** A function's or a property's context parameters (VALUE_PARAMETER); an unnamed one's name is `_`. */
    val contexts: List<KcDecl> = emptyList(),
) {
    fun has(flag: Long) = flags and flag != 0L
    val isCompanion get() = has(COMPANION)
    val isData get() = has(DATA)

    companion object {
        // Go's ka.Kind values.
        const val CLASS = 1
        const val INTERFACE = 2
        const val OBJECT = 3
        const val ENUM_CLASS = 4
        const val ANNOTATION_CLASS = 5
        const val ENUM_ENTRY = 6
        const val FUNCTION = 7
        const val PROPERTY = 8
        const val TYPE_ALIAS = 9
        const val CONSTRUCTOR = 10
        const val VALUE_PARAMETER = 11
        const val TYPE_PARAMETER = 12
        const val JAVA_FIELD = 13
        const val DESTRUCTURING = 14

        // Go's ka.Visibility values.
        const val PUBLIC = 0
        const val PRIVATE = 1
        const val PROTECTED = 2
        const val INTERNAL = 3
        const val PACKAGE_PRIVATE = 4
        const val LOCAL = 5

        // Go's ka.Modality values.
        const val FINAL = 0
        const val OPEN = 1
        const val ABSTRACT = 2
        const val SEALED = 3

        // Go's ka.Flags bits.
        const val COMPANION = 1L shl 0
        const val DATA = 1L shl 1
        const val INNER = 1L shl 2
        const val VALUE = 1L shl 3
        const val FUN = 1L shl 4
        const val EXPECT = 1L shl 5
        const val ACTUAL = 1L shl 6
        const val INLINE = 1L shl 7
        const val SUSPEND = 1L shl 8
        const val OPERATOR = 1L shl 9
        const val INFIX = 1L shl 10
        const val TAILREC = 1L shl 11
        const val EXTERNAL = 1L shl 12
        const val CONST = 1L shl 13
        const val LATEINIT = 1L shl 14
        const val MUTABLE = 1L shl 15
        const val VARARG = 1L shl 16
        const val NOINLINE = 1L shl 17
        const val CROSSINLINE = 1L shl 18
        const val HAS_DEFAULT = 1L shl 19
        const val OVERRIDE = 1L shl 20
        const val REIFIED = 1L shl 21
        const val JAVA = 1L shl 22
        const val STATIC = 1L shl 23
        const val PRIMARY = 1L shl 24
        const val BACKING_FIELD = 1L shl 25
        /** A class of the module's Java sources (with [JAVA]). */
        const val JAVA_SOURCE = 1L shl 26

        // Go's ka.Variance values.
        const val INVARIANT = 0
        const val IN = 1
        const val OUT = 2
        const val STAR = 3
    }
}

/**
 * A type; Go's ka.Type. [param] is a type parameter type's TYPE_PARAMETER
 * node in the file of the declaration it is in, 0 if it isn't in sources.
 */
internal class KcType(
    val kind: Int,
    val classId: String,
    val flags: Int,
    val param: Int,
    val name: String,
    val contexts: Int,
    val args: List<KcTypeArg>,
    /** The typealias type this type was written as: a class type of the typealias's class ID. */
    val abbrev: KcType? = null,
    /** The type's annotations as written, @A T; [abbrev]'s too. */
    val annotations: List<KcAnnotation> = emptyList(),
) {
    val isNullable get() = flags and 1 != 0
    val isFlexible get() = flags and 2 != 0
    val isDefinitelyNonNull get() = flags and 4 != 0
    val isExtension get() = flags and 8 != 0
    /** A supertype the class implements by delegation, I by x. */
    val isDelegated get() = flags and 16 != 0

    companion object {
        // Go's ka.TypeKind values.
        const val CLASS = 1
        const val PARAMETER = 2
        const val ERROR = 3
    }
}

/** A type argument; [type] is null for a star projection. */
internal class KcTypeArg(val variance: Int, val type: KcType?)

/**
 * An annotation application; [node] is its ANNOTATION_ENTRY (a nested
 * annotation's CALL_EXPRESSION), [classId] is "" if kc didn't resolve it,
 * and [args] are its arguments as written, by parameter name.
 */
// target is the use-site target as written, or "" for none; implied is set
// when Kotlin's default rule chose it ("field") for one written without.
/**
 * [typeArgs] are the type arguments written, @A<String>; null for a star
 * projection. [alias] is the class ID of the typealias the annotation names
 * its class by, or "".
 */
internal class KcAnnotation(val classId: String, val node: Int, val target: String, val implied: Boolean,
                            val args: List<Pair<String, KcValue>>, val typeArgs: List<KcType?> = emptyList(),
                            val alias: String = "")

/**
 * An annotation argument's value; Go's ka.Value. [node] is the expression
 * it is written as, 0 if it isn't (a vararg parameter's arguments).
 */
internal sealed class KcValue(val node: Int) {
    /** A constant of Go's ka.ConstKind [kind]: [bits] for integers, Boolean and Char, [float] for Float and Double. */
    class Const(node: Int, val kind: Int, val bits: Long, val float: Double, val str: String) : KcValue(node) {
        companion object {
            const val NULL = 0
            const val BOOLEAN = 1
            const val CHAR = 2
            const val BYTE = 3
            const val UBYTE = 4
            const val SHORT = 5
            const val USHORT = 6
            const val INT = 7
            const val UINT = 8
            const val LONG = 9
            const val ULONG = 10
            const val FLOAT = 11
            const val DOUBLE = 12
            const val STRING = 13
        }
    }

    class Enum(node: Int, val classId: String, val entry: String) : KcValue(node)
    class ClassLit(node: Int, val type: KcType) : KcValue(node)
    class Nested(node: Int, val annotation: KcAnnotation) : KcValue(node)
    class Array(node: Int, val elems: List<KcValue>) : KcValue(node)
    class Unsupported(node: Int) : KcValue(node)

    companion object {
        // Go's ka.ValueKind values.
        const val CONST = 1
        const val ENUM = 2
        const val CLASS = 3
        const val ANNOTATION = 4
        const val ARRAY = 5
        const val UNSUPPORTED = 6
    }
}

/**
 * KcTimer measures consecutive phases when the environment has KC_TIMING,
 * and writes them, in ms, to standard error on a line that starts with
 * "kc-jvm:" (bench/ksp).
 */
internal class KcTimer {
    private var last = System.nanoTime()
    private val parts = StringBuilder()

    fun mark(name: String) {
        if (!ON) return
        val now = System.nanoTime()
        parts.append(' ').append(name).append('=').append("%.1f".format((now - last) / 1e6))
        last = now
    }

    fun print(what: String) {
        if (ON) System.err.println("kc-jvm: $what$parts")
    }

    companion object {
        val ON = System.getenv("KC_TIMING") != null
    }
}

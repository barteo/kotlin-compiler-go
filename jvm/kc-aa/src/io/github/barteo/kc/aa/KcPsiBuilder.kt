package io.github.barteo.kc.aa

import com.intellij.lang.ASTFactory
import com.intellij.lang.ASTNode
import com.intellij.openapi.fileTypes.FileType
import com.intellij.openapi.project.Project
import com.intellij.openapi.vfs.VirtualFile
import com.intellij.psi.FileViewProvider
import com.intellij.psi.PsiFile
import com.intellij.psi.PsiFileFactory
import com.intellij.psi.PsiManager
import com.intellij.psi.SingleRootFileViewProvider
import com.intellij.psi.impl.source.tree.CompositeElement
import com.intellij.psi.impl.source.tree.FileElement
import com.intellij.psi.impl.source.tree.PsiWhiteSpaceImpl
import com.intellij.psi.impl.source.tree.TreeElement
import com.intellij.psi.tree.ICompositeElementType
import com.intellij.psi.tree.ICustomParsingType
import com.intellij.psi.tree.IElementType
import com.intellij.psi.tree.ILazyParseableElementType
import io.github.barteo.kc.Wire
import java.lang.ref.SoftReference
import org.jetbrains.kotlin.idea.KotlinFileType
import org.jetbrains.kotlin.idea.KotlinLanguage
import org.jetbrains.kotlin.lexer.KtTokens
import org.jetbrains.kotlin.psi.KtFile

/**
 * A Kotlin file's PSI built from kc's parse of its text (Go's OpKaTree)
 * instead of kotlin-compiler's parser. kc's parser is a port of Kotlin's,
 * so the trees have the same nodes; building the AST from kc's tree saves
 * the JVM the parse, and compiling the parser, which on a linter's run on
 * all cores was a fifth of the JIT's work.
 *
 * The nodes are made as `PsiBuilderImpl` makes them: whitespace as
 * [PsiWhiteSpaceImpl], other tokens through [ASTFactory.leaf], a KDoc
 * comment as the lazily parsed element it is there, and an element through
 * [ASTFactory.composite], or, for a type parsed lazily that doesn't make its
 * own composite nodes, as an already parsed lazy element. Leaf texts are
 * interned in the file's char table, as the parser's are.
 *
 * `-Dkc.psi=parser` parses with kotlin-compiler's parser, as before, and
 * `-Dkc.psi=verify` also parses each file with it and reports where the
 * trees differ. A text with syntax errors is parsed by kotlin-compiler, whose
 * error elements carry messages kc's tree doesn't.
 */
internal object KcPsiBuilder {
    /** kc, parser or verify. */
    val mode: String = System.getProperty("kc.psi") ?: "kc"

    val enabled get() = mode != "parser"

    /** The element type of each of kc's kinds, by number (psi/kinds.txt). */
    private val types: Array<IElementType?> by lazy { KcKinds.types() }

    /** The tree of [text], a file of element type [fileType], built from kc's parse; null if kc doesn't give one. */
    fun build(text: CharSequence, fileType: ILazyParseableElementType): FileElement? {
        val r = Wire.Reader(KcOps.tree(text.toString()))
        if (r.readUint() != 0L) return null
        val root = KcFileElement(fileType)
        val table = root.charTable
        if (r.readUint().toInt() != KcKinds.file) return null
        val v = r.readUint()
        if (v and 1L != 0L) return null
        var offset = 0

        fun node(): TreeElement {
            val type = types[r.readUint().toInt()] ?: error("kc: a kind with no element type")
            val v = r.readUint()
            if (v and 1L != 0L) {
                val end = offset + (v ushr 1).toInt()
                val t = table.intern(text, offset, end)
                offset = end
                return when {
                    KtTokens.WHITESPACES.contains(type) -> PsiWhiteSpaceImpl(t)
                    type is ICustomParsingType -> type.parse(t, table) as TreeElement
                    type is ILazyParseableElementType -> ASTFactory.lazy(type, t)
                    else -> ASTFactory.leaf(type, t)
                }
            }
            val e: CompositeElement =
                if (type is ILazyParseableElementType && type !is ICompositeElementType) ASTFactory.lazy(type, null) else ASTFactory.composite(type)
            repeat((v ushr 1).toInt()) { e.rawAddChildrenWithoutNotifications(node()) }
            return e
        }

        repeat((v ushr 1).toInt()) { root.rawAddChildrenWithoutNotifications(node()) }
        if (offset != text.length) return null
        root.keepText(text)
        return root
    }

    /**
     * Compares [kc]'s tree with [parsed]'s, node by node in preorder, the
     * children of a KDoc comment left out as kc numbers them, and prints the
     * first difference: the type, the node's class or the text range.
     */
    fun verify(path: String, kc: ASTNode, parsed: ASTNode) {
        val a = KcRound.preorder(kc)
        val b = KcRound.preorder(parsed)
        for (i in 1 until minOf(a.size, b.size)) {
            val x = a[i]
            val y = b[i]
            if (x.elementType !== y.elementType || x.javaClass != y.javaClass || x.textRange != y.textRange) {
                System.err.println("kc: psi of $path differs at node $i: kc ${x.elementType}/${x.javaClass.simpleName} ${x.textRange}, parser ${y.elementType}/${y.javaClass.simpleName} ${y.textRange}")
                return
            }
        }
        if (a.size != b.size) System.err.println("kc: psi of $path has ${a.size - 1} nodes from kc, ${b.size - 1} from the parser")
    }
}

/**
 * The file element [KcPsiBuilder] builds: an already parsed [FileElement],
 * as `ASTFactory.lazy(fileType, null)` makes, that keeps the file's text as
 * the parser's keeps it once parsed (`LazyParseableElement` holds it in a
 * soft reference), so [getText] doesn't join the leaves' texts again. Joining
 * them asserts read access, which needs the IntelliJ application, and a
 * file's text is also read after it's gone, as detekt's tests do. A change
 * to the tree drops the text, as it does the parser's.
 */
internal class KcFileElement(type: IElementType) : FileElement(type, null) {
    @Volatile private var kept: SoftReference<CharSequence>? = null

    /** Keeps [text], the file's text, once the tree is built. */
    fun keepText(text: CharSequence) {
        kept = SoftReference(text)
    }

    override fun getText(): String = kept?.get()?.toString() ?: super.getText()

    override fun getChars(): CharSequence = kept?.get() ?: super.getChars()

    override fun clearCaches() {
        super.clearCaches()
        kept = null
    }
}

/** A Kotlin file whose tree [KcPsiBuilder] builds. */
internal class KcKtFile(viewProvider: FileViewProvider) : KtFile(viewProvider, false) {
    override fun createFileElement(text: CharSequence): FileElement {
        val type = fileElementType ?: return super.createFileElement(text)
        val built = runCatching { KcPsiBuilder.build(text, type) }.getOrNull()
        if (KcStats.enabled) KcStats.count(if (built == null) "a file's PSI parsed by kotlin-compiler" else "a file's PSI built from kc's parse", null)
        if (built == null) return super.createFileElement(text)
        if (KcPsiBuilder.mode == "verify") {
            val parsed = PsiFileFactory.getInstance(project).createFileFromText("verify.kt", KotlinLanguage.INSTANCE, text)
            KcPsiBuilder.verify(viewProvider.virtualFile.path, built, parsed.node)
        }
        return built
    }
}

/** The view provider of a Kotlin source file, whose PSI is a [KcKtFile]. */
internal class KcViewProvider(manager: PsiManager, file: VirtualFile) : SingleRootFileViewProvider(manager, file, true) {
    override fun createFile(project: Project, file: VirtualFile, fileType: FileType): PsiFile? =
        if (fileType == KotlinFileType.INSTANCE && file.extension == "kt") KcKtFile(this) else super.createFile(project, file, fileType)
}

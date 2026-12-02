// The warnings kotlinc 2.5.0 reports of @JvmExposeBoxed names that are
// valid JVM names but not Java identifiers, which Java code can't call,
// as TestWarningsExposeBoxedNames reads them: each line ends with a
// comment naming the warnings it reports, if any.
@file:OptIn(ExperimentalStdlibApi::class)

@JvmInline
value class IC(val s: String)

@JvmExposeBoxed("bad name") // JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER
fun spaces(ic: IC) {}

@JvmExposeBoxed("with-dash") // JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER
fun dash(ic: IC) {}

@JvmExposeBoxed("1digit") // JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER
fun digit(ic: IC) {}

@JvmExposeBoxed("class") // JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER
fun keyword(ic: IC) {}

@JvmExposeBoxed("_") // JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER
fun underscore(ic: IC) {}

@JvmExposeBoxed("record")
fun contextual(ic: IC) {}

@JvmExposeBoxed("café")
fun letters(ic: IC) {}

@JvmExposeBoxed("𐐀")
fun surrogates(ic: IC) {}

@JvmExposeBoxed("\$dollar")
fun dollar(ic: IC) {}

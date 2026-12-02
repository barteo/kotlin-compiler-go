package check

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// javaKeywords are the words Java source can't use as an identifier, as
// kotlinc's isValidJavaIdentifier lists them: JLS 3.9's keywords, the
// literals true, false and null, and _. Contextual keywords (record,
// yield, var, ...) are identifiers.
var javaKeywords = map[string]bool{
	"abstract": true, "assert": true, "boolean": true, "break": true, "byte": true, "case": true,
	"catch": true, "char": true, "class": true, "const": true, "continue": true, "default": true,
	"do": true, "double": true, "else": true, "enum": true, "extends": true, "final": true,
	"finally": true, "float": true, "for": true, "goto": true, "if": true, "implements": true,
	"import": true, "instanceof": true, "int": true, "interface": true, "long": true, "native": true,
	"new": true, "package": true, "private": true, "protected": true, "public": true, "return": true,
	"short": true, "static": true, "strictfp": true, "super": true, "switch": true,
	"synchronized": true, "this": true, "throw": true, "throws": true, "transient": true, "try": true,
	"void": true, "volatile": true, "while": true,
	"true": true, "false": true, "null": true,
	"_": true,
}

// validJavaIdentifier reports whether s can be an identifier in Java
// source, as Character.isJavaIdentifierStart and isJavaIdentifierPart
// judge its code points.
func validJavaIdentifier(s string) bool {
	if s == "" || javaKeywords[s] || !utf8.ValidString(s) {
		return false
	}
	for i, r := range s {
		if i == 0 && !javaIdentifierStart(r) || i > 0 && !javaIdentifierPart(r) {
			return false
		}
	}
	return true
}

// javaIdentifierStart is Character.isJavaIdentifierStart: a letter, a
// letter number, a currency symbol or a connecting punctuation mark.
func javaIdentifierStart(r rune) bool {
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Sc, r) || unicode.Is(unicode.Pc, r)
}

// javaIdentifierPart is Character.isJavaIdentifierPart: what may start
// one, digits, combining marks, and the ignorable characters (format
// characters and the controls U+0000-U+0008, U+000E-U+001B and
// U+007F-U+009F).
func javaIdentifierPart(r rune) bool {
	switch {
	case javaIdentifierStart(r), unicode.Is(unicode.Nd, r), unicode.Is(unicode.Mn, r), unicode.Is(unicode.Mc, r), unicode.Is(unicode.Cf, r):
		return true
	case r <= 0x08, r >= 0x0e && r <= 0x1b, r >= 0x7f && r <= 0x9f:
		return true
	}
	return false
}

// exposeBoxedJavaName warns of the name of @JvmExposeBoxed a, a valid JVM
// name, that Java code can't call the exposed declaration by.
func (c *Checker) exposeBoxedJavaName(name string, pos syntax.Pos) {
	// kc's strings are UTF-8, so the lexer turns each half of a surrogate
	// pair written as escapes ("\uD801\uDC00") into U+FFFD: such a name
	// may well be a Java identifier, which kc can't tell.
	if strings.ContainsRune(name, utf8.RuneError) {
		return
	}
	if !validJavaIdentifier(name) {
		c.warnf(pos, "JVM_EXPOSE_BOXED_NAME_IS_NOT_JAVA_IDENTIFIER", "Name '%s' is not a valid Java identifier, so the exposed declaration cannot be called from Java.", name)
	}
}

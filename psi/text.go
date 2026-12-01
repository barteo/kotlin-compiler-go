package psi

import "strings"

// SourceText returns a source file's bytes as the text Kotlin's parser
// reads: with each "\r\n" and each lone "\r" converted to "\n", as
// IntelliJ's LoadTextUtil converts them when it loads a file for kotlinc
// and for PSI. Kotlin's lexer, and so this package's, takes no other line
// separator, so a file with Windows line separators parses as kotlinc
// parses it, and offsets agree with those of the JVM's PSI of the file.
func SourceText(b []byte) string {
	s := string(b)
	if !strings.Contains(s, "\r") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

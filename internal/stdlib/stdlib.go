// Package stdlib embeds the Kotlin standard library in kc, so that
// kc run runs Kotlin programs with nothing else installed, when kc is
// built with -tags kc_embed_stdlib:
//
//	go generate ./internal/stdlib
//	go build -tags kc_embed_stdlib ./cmd/kc
//
// go generate fetches kotlin-stdlib.jar, of the Kotlin release kc
// follows (classfile.KotlinVersion), from Maven Central and checks its
// sha256; the jar isn't committed. The embedded jar is the class path
// entry classpath.EmbeddedStdlib, which kc run falls back to when it
// finds no standard library in KOTLIN_HOME or beside kotlinc on PATH
// (classpath.FindStdlibOrEmbedded). Without the tag, this package
// embeds nothing.
package stdlib

//go:generate go run ../../tools/fetchstdlib -o kotlin-stdlib.jar

// Embedded reports whether this kc carries the standard library.
func Embedded() bool { return embedded }

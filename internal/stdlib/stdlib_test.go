package stdlib

import (
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// TestEmbedded checks that a kc built with -tags kc_embed_stdlib carries
// the standard library of the Kotlin release it follows.
func TestEmbedded(t *testing.T) {
	if !Embedded() {
		t.Skip("built without kc_embed_stdlib")
	}
	p, err := classpath.Open("", []string{classpath.EmbeddedStdlib})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if !p.Has("kotlin/Unit") || !p.HasKotlin() {
		t.Error("the embedded jar has no kotlin/Unit")
	}
	data, err := p.File("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	m := classpath.ParseManifest(string(data))
	if m["Implementation-Title"] != "kotlin-stdlib" || m["Implementation-Version"] != classfile.KotlinVersion {
		t.Errorf("embedded jar is %s %s, want kotlin-stdlib %s", m["Implementation-Title"], m["Implementation-Version"], classfile.KotlinVersion)
	}
}

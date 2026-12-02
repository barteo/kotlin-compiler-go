package classpath

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestEmbeddedJar checks that a jar held in memory is a class path
// entry like a jar file.
func TestEmbeddedJar(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	class := classfile.NewClass(classfile.AccPublic|classfile.AccSuper, "demo/A", "java/lang/Object").Bytes()
	for name, data := range map[string][]byte{
		"demo/A.class":                class,
		"META-INF/main.kotlin_module": {1, 2, 3},
		"demo/res.txt":                []byte("hello"),
	} {
		w, _ := zw.Create(name)
		w.Write(data)
	}
	zw.Close()
	RegisterEmbedded("test-embedded.jar", buf.Bytes())

	p, err := Open("", []string{EmbeddedPrefix + "test-embedded.jar"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if got, err := p.Bytes("demo/A"); err != nil || !bytes.Equal(got, class) {
		t.Errorf("Bytes(demo/A) = %d bytes, %v", len(got), err)
	}
	if got, err := p.Resource("META-INF/main.kotlin_module"); err != nil || !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Errorf("Resource = %v, %v", got, err)
	}
	if got, err := p.File("demo/res.txt"); err != nil || string(got) != "hello" {
		t.Errorf("File = %q, %v", got, err)
	}

	if _, err := Open("", []string{EmbeddedPrefix + "missing.jar"}); err == nil || !strings.Contains(err.Error(), "no such embedded jar") {
		t.Errorf("Open of an unregistered jar: %v", err)
	}
}

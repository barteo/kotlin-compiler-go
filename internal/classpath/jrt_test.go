package classpath

import (
	"bytes"
	"os"
	"slices"
	"testing"
)

// TestJRT reads a JDK's image as the jrt:/ file system shows it.
func TestJRT(t *testing.T) {
	home := os.Getenv("KC_TEST_JDK")
	if home == "" {
		home = "/usr/lib/jvm/java-21-openjdk-amd64"
	}
	if _, err := os.Stat(home + "/lib/modules"); err != nil {
		t.Skip("no JDK image at ", home)
	}
	r, err := OpenJRT(home)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	root, _ := r.List("/")
	if !slices.Equal(root, []string{"modules", "packages"}) {
		t.Errorf("/ = %v", root)
	}
	mods, _ := r.List("/modules")
	if !slices.Contains(mods, "java.base") {
		t.Errorf("/modules = %v", mods)
	}
	if dir, _, ok := r.Stat("/modules/java.base/java/lang"); !ok || !dir {
		t.Error("java/lang isn't a directory")
	}
	p := "/modules/java.base/java/lang/Object.class"
	_, size, ok := r.Stat(p)
	b, err := r.Read(p)
	if !ok || err != nil || int64(len(b)) != size || !bytes.HasPrefix(b, []byte{0xCA, 0xFE, 0xBA, 0xBE}) {
		t.Errorf("Object.class: ok %v, size %d, %d bytes, %v", ok, size, len(b), err)
	}
	if _, err := r.Read("/modules/java.base/module-info.class"); err != nil {
		t.Error(err)
	}
	if ms, _ := r.List("/packages/java.lang"); !slices.Equal(ms, []string{"java.base"}) {
		t.Errorf("/packages/java.lang = %v", ms)
	}
	if dir, _, ok := r.Stat("/packages/java.lang/java.base"); !ok || !dir {
		t.Error("package link isn't a directory")
	}
}

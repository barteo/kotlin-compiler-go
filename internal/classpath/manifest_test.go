package classpath

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseManifest(t *testing.T) {
	m := ParseManifest("Manifest-Version: 1.0\r\nMain-Class: com.example.Ma\r\n in\r\nClass-Path: a.jar lib/b%20c.jar\r\n  d.jar\r\nX:\r\n\r\nName: p/C.class\r\nMain-Class: no\r\n")
	want := map[string]string{"Manifest-Version": "1.0", "Main-Class": "com.example.Main", "Class-Path": "a.jar lib/b%20c.jar d.jar", "X": ""}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("ParseManifest = %q, want %q", m, want)
	}
	got := ManifestClassPath(filepath.FromSlash("/apps/app.jar"), m["Class-Path"]+" http://example.com/x.jar file:/opt/e.jar ../f.jar")
	wantCP := []string{"/apps/a.jar", "/apps/lib/b c.jar", "/apps/d.jar", "/opt/e.jar", "/f.jar"}
	for i := range wantCP {
		wantCP[i] = filepath.FromSlash(wantCP[i])
	}
	if !reflect.DeepEqual(got, wantCP) {
		t.Errorf("ManifestClassPath = %q, want %q", got, wantCP)
	}
}

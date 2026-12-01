// Command krtarchive writes internal/krt/classes.bin, the class files of
// kc's runtime library that kc embeds, from the Java declarations under
// internal/krt/java. Run it after changing the declarations, as go
// generate ./internal/krt does after krtgen; unlike krtgen, it needs no
// JDK.
//
//	go run ./tools/krtarchive [-root internal/krt]
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/barteo/kotlin-compiler-go/internal/krt"
)

func main() {
	root := flag.String("root", "internal/krt", "the runtime library's directory")
	flag.Parse()
	classes, err := krt.Build(os.DirFS(*root))
	if err != nil {
		fmt.Fprintln(os.Stderr, "krtarchive:", err)
		os.Exit(1)
	}
	out := filepath.Join(*root, "classes.bin")
	data := krt.Archive(classes)
	if old, err := os.ReadFile(out); err == nil && bytes.Equal(old, data) {
		return
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "krtarchive:", err)
		os.Exit(1)
	}
	fmt.Printf("krtarchive: wrote %d classes, %d bytes, to %s\n", len(classes), len(data), out)
}

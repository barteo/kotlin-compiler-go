//go:build kc_embed_stdlib

package stdlib

import (
	_ "embed"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// A build that fails here on a missing kotlin-stdlib.jar needs
// go generate ./internal/stdlib first.
//
//go:embed kotlin-stdlib.jar
var jar []byte

const embedded = true

func init() { classpath.RegisterEmbedded("kotlin-stdlib.jar", jar) }

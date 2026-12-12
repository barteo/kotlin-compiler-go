package lower

import (
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// Compiler parses and lowers the files of a compilation: psi's compile
// mode written as events (psi.Parser.ParseEvents), lowered from a tree
// built straight from them, with no psi snapshot and no provenance. It
// keeps its buffers between files; it is not safe for concurrent use.
type Compiler struct {
	p  psi.Parser
	ev psimode.Events
	t  tree
}

// File parses and lowers src as File lowers psi.Parse(path, src). ok is
// false when psi reports syntax errors: the file is then to be parsed in
// full and lowered by File or FileRecovering.
func (c *Compiler) File(path, src string) (f *syntax.File, errs []*syntax.Error, ok bool) {
	f, errs, ok, _, _, _ = c.file(path, src)
	return f, errs, ok
}

// file is File, timed: psi's stages, building the tree and lowering.
func (c *Compiler) file(path, src string) (*syntax.File, []*syntax.Error, bool, psi.ParseStages, time.Duration, time.Duration) {
	st := c.p.ParseEvents(path, src, &c.ev)
	if c.ev.Bad {
		return nil, nil, false, st, 0, 0
	}
	t0 := time.Now()
	c.t.fromEvents(src, &c.ev)
	t1 := time.Now()
	f, _, errs := lowerFile(&c.t, path, false, false, true)
	return f, errs, true, st, t1.Sub(t0), time.Since(t1)
}

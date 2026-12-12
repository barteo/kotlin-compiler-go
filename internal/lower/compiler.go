package lower

import (
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// Compiler parses and lowers the files of a compilation, with no psi
// snapshot and no provenance: psi's compile mode given to the bottom-up
// lowering (bottomUp) as it is written. A file that lowering declines is
// written as events (psi.Parser.WriteEvents), without parsing it again,
// and lowered top-down from a tree built from them. It keeps its buffers
// between files; it is not safe for concurrent use.
type Compiler struct {
	p     psi.Parser
	u     bottomUp
	lines []int32
	ev    psimode.Events
	t     tree
	// TopDown turns the bottom-up lowering off: for tests and timing.
	TopDown bool
	// Declined, if not nil, counts the files declined by the kind of
	// node that declined them.
	Declined map[psi.Kind]int
	// declines, if not nil, receives each decline: for tests.
	declines func(buDecline)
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
	if c.TopDown {
		st := c.p.ParseEvents(path, src, &c.ev)
		if c.ev.Bad {
			return nil, nil, false, st, 0, 0
		}
		return c.topDown(path, src, st)
	}
	c.lines = lineStarts(src, c.lines)
	c.u.reset(path, src, c.lines)
	st, ok, declined := c.bottomUp(path, src)
	if ok && !declined {
		return c.u.finish(), nil, true, st, 0, 0
	}
	c.p.WriteEvents(src, &c.ev)
	if c.ev.Bad {
		return nil, nil, false, st, 0, 0
	}
	return c.topDown(path, src, st)
}

// bottomUp runs ParseInto with c.u, and reports whether c.u declined.
func (c *Compiler) bottomUp(path, src string) (st psi.ParseStages, ok, declined bool) {
	defer func() {
		if r := recover(); r != nil {
			d, isDecline := r.(buDecline)
			if !isDecline {
				panic(r)
			}
			if c.Declined != nil {
				c.Declined[d.kind]++
			}
			if c.declines != nil {
				c.declines(d)
			}
			ok, declined = true, true
		}
	}()
	st, ok = c.p.ParseInto(path, src, &c.u)
	return st, ok, false
}

func (c *Compiler) topDown(path, src string, st psi.ParseStages) (*syntax.File, []*syntax.Error, bool, psi.ParseStages, time.Duration, time.Duration) {
	t0 := time.Now()
	c.t.fromEvents(src, &c.ev)
	t1 := time.Now()
	f, _, errs := lowerFile(&c.t, path, false, false, true)
	return f, errs, true, st, t1.Sub(t0), time.Since(t1)
}

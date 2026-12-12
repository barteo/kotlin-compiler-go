package psi

import (
	"strings"
	"time"
	"unsafe"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
)

// ParseStages reports where ParseMeasured spent its time.
type ParseStages struct {
	Lex       time.Duration
	Events    time.Duration // parsing into the production list
	Publish   time.Duration // building the arena
	Positions time.Duration // line and UTF-16 tables
}

// maxNesting bounds bracket nesting. The parser is recursive; deeper input
// is kept as a flat, lossless tree with a diagnostic instead.
const maxNesting = 512

// Parser parses Kotlin source. Its zero value is ready to use. A Parser
// reuses its buffers between calls and is not safe for concurrent use;
// snapshots never share its buffers.
type Parser struct {
	kinds  []Kind
	starts []int32
	soft   []Kind
	lexed  []Kind
	// top is the builder of the file; reparsers are those of the lazily
	// collapsed nodes, kept with their storage.
	top       builder
	reparsers []*reparser
	ew        eventWriter // ParseEvents' writer, kept for its storage
	sw        sinkWriter  // ParseInto's
	deep      bool        // ParseInto's input nests too deep
	// kp parses top, and lexStack is the lexer's stack: both are kept for
	// reuse.
	kp       *kotlinParsing
	lexStack []lexFrame
}

// lex tokenizes text into p's token slices and returns its bracket
// nesting.
func (p *Parser) lex(text string) int {
	var depth int
	p.kinds, p.starts, p.soft, p.lexStack, depth = tokenize(text, p.kinds[:0], p.starts[:0], p.soft[:0], p.lexStack[:0])
	return depth
}

// topParsing returns the parsing of p.top, as createForTopLevel (lazy)
// or createForTopLevelNonLazy would make it.
func (p *Parser) topParsing(lazy bool) *kotlinParsing {
	kp := p.kp
	if kp == nil {
		kp = newKotlinParsing(&p.top, true, lazy)
		p.kp = kp
		return kp
	}
	// A new parsing's state: its patterns are reset before each use, and
	// the failed attempts are another file's.
	kp.isLazy, kp.expr.isLazy = lazy, lazy
	clear(kp.failed)
	return kp
}

// Parse parses text as the file at path. It never fails: syntax errors are
// reported by Snapshot.Diagnostics. It is safe for concurrent use.
func Parse(path, text string) *Snapshot {
	var p Parser
	return p.Parse(path, text)
}

// Parse parses text as the file at path.
func (p *Parser) Parse(path, text string) *Snapshot {
	s, _ := p.ParseMeasured(path, text)
	return s
}

// RetainedBytes returns the size of the buffers the Parser keeps.
func (p *Parser) RetainedBytes() int {
	n := cap(p.kinds)*2 + cap(p.starts)*4 + cap(p.soft)*2 + cap(p.lexed)*2 + p.top.retainedBytes()
	for _, r := range p.reparsers {
		n += r.b.retainedBytes()
	}
	return n
}

// retainedBytes returns the size of the slices b keeps for reuse.
func (b *builder) retainedBytes() int {
	return cap(b.markers)*int(unsafe.Sizeof(markerData{})) + cap(b.prods)*int(unsafe.Sizeof(prod{})) +
		len(b.msgs)*int(unsafe.Sizeof("")) + cap(b.remaps)*int(unsafe.Sizeof(remap{})) + cap(b.newlines) + cap(b.join)
}

// ParseMeasured is Parse that also reports stage timings.
func (p *Parser) ParseMeasured(path, text string) (*Snapshot, ParseStages) {
	return p.parse(path, text, false)
}

// ParseOptions is ParseMeasured in one of the internal modes that o
// selects (see psimode.Options). A compile-mode snapshot has no trivia
// leaves, and its UTF-16 offsets are those of an ASCII source.
func (p *Parser) ParseOptions(path, text string, o psimode.Options) (*Snapshot, ParseStages) {
	if o.Compile {
		return p.parseMode(path, text, modeCompile)
	}
	return p.parse(path, text, false)
}

// ParseEvents parses text as ParseOptions does in compile mode, but
// writes the tree to ev as events (see psimode.Events) rather than
// building a Snapshot. ev's slices are reused. Stages but Positions are
// timed.
func (p *Parser) ParseEvents(path, text string, ev *psimode.Events) ParseStages {
	var st ParseStages
	t0 := time.Now()
	depth := p.lex(text)
	t1 := time.Now()
	st.Lex = t1.Sub(t0)
	ev.Nodes, ev.Kids, ev.Toks, ev.Bad = ev.Nodes[:0], ev.Kids[:0], ev.Toks[:0], false
	if depth > maxNesting {
		ev.Bad = true
		st.Events = time.Since(t1)
		return st
	}
	b := &p.top
	b.reset(text, p.kinds, p.starts, p.soft, false)
	kp := p.topParsing(false)
	if strings.HasSuffix(path, ".kts") {
		kp.parseScript()
	} else {
		kp.parseFile()
	}
	t2 := time.Now()
	st.Events = t2.Sub(t1)
	p.writeEvents(text, ev)
	st.Publish = time.Since(t2)
	return st
}

// ParseInto parses text as ParseEvents does, but gives the tree to sink
// as it is written. ok is false when the parse has an error element, or
// when sink stopped the tree; WriteEvents then writes the same parse as
// events, until the Parser parses again. Stages but Positions are timed.
func (p *Parser) ParseInto(path, text string, sink psimode.Sink) (st ParseStages, ok bool) {
	t0 := time.Now()
	depth := p.lex(text)
	t1 := time.Now()
	st.Lex = t1.Sub(t0)
	b := &p.top
	if depth > maxNesting {
		p.deep = true
		st.Events = time.Since(t1)
		return st, false
	}
	p.deep = false
	b.reset(text, p.kinds, p.starts, p.soft, false)
	kp := p.topParsing(false)
	if strings.HasSuffix(path, ".kts") {
		kp.parseScript()
	} else {
		kp.parseFile()
	}
	t2 := time.Now()
	st.Events = t2.Sub(t1)
	w := &p.sw
	*w = sinkWriter{sink: sink, srcLen: int32(len(text)), open: w.open[:0]}
	ok = w.emit(b)
	w.sink = nil
	st.Publish = time.Since(t2)
	return st, ok
}

// WriteEvents writes the parse ParseInto made last to ev, as ParseEvents
// would have. ev's slices are reused.
func (p *Parser) WriteEvents(text string, ev *psimode.Events) {
	ev.Nodes, ev.Kids, ev.Toks, ev.Bad = ev.Nodes[:0], ev.Kids[:0], ev.Toks[:0], false
	if p.deep {
		ev.Bad = true
		return
	}
	p.writeEvents(text, ev)
}

func (p *Parser) writeEvents(text string, ev *psimode.Events) {
	// About 0.9 of the tokens aren't trivia, and there are 0.6 nodes for
	// each of those.
	if n := len(p.kinds); cap(ev.Toks) < n {
		ev.Toks = make([]int32, 0, n)
		ev.Nodes = make([]psimode.Node, 0, n+n*3/4)
		ev.Kids = make([]int32, 0, n+n*3/4)
	}
	w := &p.ew
	*w = eventWriter{ev: ev, srcLen: int32(len(text)), stack: w.stack[:0], open: w.open[:0], ends: w.ends[:0], empty: w.empty[:0]}
	w.emit(&p.top)
	w.ev = nil
}

// parseMode is how parse builds the tree.
type parseMode uint8

const (
	modeLazy    parseMode = iota // collapse blocks and lambdas, reparse them when the tree is built
	modeEager                    // parse blocks and lambdas where they occur
	modeCompile                  // eagerly, and without trivia leaves or UTF-16 tables
)

// parse parses text as the file at path. With eager set, blocks and
// lambdas are parsed where they occur rather than collapsed and reparsed
// when the tree is built, as Kotlin's non-lazy parser does; the tree is
// the same (TestEagerLazySame).
func (p *Parser) parse(path, text string, eager bool) (*Snapshot, ParseStages) {
	if eager {
		return p.parseMode(path, text, modeEager)
	}
	return p.parseMode(path, text, modeLazy)
}

func (p *Parser) parseMode(path, text string, mode parseMode) (*Snapshot, ParseStages) {
	var st ParseStages
	t0 := time.Now()
	depth := p.lex(text)
	eager := mode != modeLazy
	if !eager {
		// Lazily collapsed nodes are reparsed from the tokens as lexed.
		p.lexed = append(p.lexed[:0], p.kinds...)
	}
	t1 := time.Now()
	st.Lex = t1.Sub(t0)

	// The tree's arena goes to the snapshot. Kotlin has about 1.7 nodes
	// per token, and about 1.4 but for trivia.
	size := len(p.kinds) + len(p.kinds)*3/4 + 16
	if mode == modeCompile {
		size = len(p.kinds) + len(p.kinds)*2/5 + 16
	}
	w := treeWriter{nodes: make([]node, 1, size), lexed: p.lexed, reparsers: p.reparsers, noTrivia: mode == modeCompile}
	if depth > maxNesting {
		w.open(KindFILE, 0)
		b := newBuilder(text, p.kinds, p.starts, p.soft, false)
		w.leaves(b, 0, b.n)
		w.close(int32(len(text)))
		w.syntaxError(0, int32(len(text)), "nesting too deep")
		st.Events = time.Since(t1)
	} else {
		b := &p.top
		b.reset(text, p.kinds, p.starts, p.soft, !eager)
		kp := p.topParsing(!eager)
		if strings.HasSuffix(path, ".kts") {
			kp.parseScript()
		} else {
			kp.parseFile()
		}
		t2 := time.Now()
		st.Events = t2.Sub(t1)
		w.emit(b)
		st.Publish = time.Since(t2)
	}
	p.reparsers = w.reparsers
	nodes := w.nodes
	if cap(nodes)-len(nodes) > len(nodes)/4 {
		// The estimate was well off: don't keep the excess.
		nodes = append([]node(nil), nodes...)
	}
	t3 := time.Now()
	s := newSnapshot(path, text, nodes, w.diags, mode != modeCompile)
	st.Positions = time.Since(t3)
	return s, st
}

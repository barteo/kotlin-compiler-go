package psi

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
)

// Tree building: a port of PsiBuilderImpl.balanceWhiteSpaces and of the
// parts of its tree construction psi needs, plus the edge binders from
// KotlinWhitespaceAndCommentsBinders.kt (see THIRD_PARTY_NOTICES.md).

// edgePosition is WhitespacesAndCommentsBinder.getEdgePosition for the
// trivia tokens [lo, hi) of b.
func (b *builder) edgePosition(binder binderID, lo, hi int) int {
	size := hi - lo
	if size == 0 {
		return 0
	}
	typ := func(i int) Kind { return b.types[lo+i] }
	text := func(i int) string { return b.src[b.starts[lo+i]:b.starts[lo+i+1]] }
	switch binder {
	case defaultLeftBinder:
		return size
	case defaultRightBinder, doNotBindAnything, precedingAllBinder:
		return 0
	case trailingAllBinder:
		return size
	case precedingDocCommentsBinder:
		for i := size - 1; i >= 0; i-- {
			if typ(i) == kDocComment {
				return i
			}
		}
		return size
	case precedingCommentsBinder:
		for i := size - 1; i >= 0; i-- {
			if typ(i) == kDocComment {
				return i
			}
		}
		result := size
	loop:
		for i := size - 1; i >= 0; i-- {
			switch t := typ(i); {
			case t == KindWHITE_SPACE:
				if strings.Count(text(i), "\n") > 1 {
					break loop
				}
			case commentTokens.has(t):
				if i == 0 || typ(i-1) == KindWHITE_SPACE && strings.Contains(text(i-1), "\n") {
					result = i
				}
			default:
				break loop
			}
		}
		return result
	case trailingCommentsBinder:
		result := 0
	tloop:
		for i := 0; i < size; i++ {
			switch typ(i) {
			case KindWHITE_SPACE:
				if strings.Contains(text(i), "\n") {
					break tloop
				}
			case KindEOL_COMMENT, KindBLOCK_COMMENT:
				result = i + 1
			default:
				break tloop
			}
		}
		return result
	case precedingAllCommentsBinder:
		if typ(0) == KindWHITE_SPACE {
			return 1
		}
		return 0
	case trailingAllCommentsBinder:
		if typ(size-1) == KindWHITE_SPACE {
			return size - 1
		}
		return size
	case bindFirstShebangWithWhitespaceOnly:
		if typ(0) == KindSHEBANG_COMMENT {
			if size > 1 && typ(1) == KindWHITE_SPACE {
				return 2
			}
			return 1
		}
		return 0
	}
	return 0
}

// binderOf returns the edge binder of production entry p.
func (b *builder) binderOf(p prod) binderID {
	if p.kind == prodStart {
		return b.markers[p.m].left()
	}
	return b.markers[p.m].right()
}

// balanceWhiteSpaces is PsiBuilderImpl.balanceWhiteSpaces: it moves every
// production edge across adjacent trivia as its binder decides.
func (b *builder) balanceWhiteSpaces() {
	last := 0
	for i := 1; i < len(b.prods)-1; i++ {
		item := &b.prods[i]
		prev := int(b.prods[i-1].lex)
		wsStart := max(int(item.lex), last)
		for wsStart > prev && isWhitespaceOrComment(b.types[wsStart-1]) {
			wsStart--
		}
		wsEnd := wsStart
		for wsEnd < b.n && isWhitespaceOrComment(b.types[wsEnd]) {
			wsEnd++
		}
		if wsStart != wsEnd {
			item.lex = int32(wsStart + b.edgePosition(b.binderOf(*item), wsStart, wsEnd))
		} else if int(item.lex) < wsStart {
			item.lex = int32(wsStart)
		}
		last = int(item.lex)
	}
}

// node is one arena entry. IDs are indexes; 0 means none.
type node struct {
	kind        Kind
	leaf        bool
	start, end  int32
	parent      NodeID
	firstChild  NodeID
	nextSibling NodeID
	prevSibling NodeID
	subtreeEnd  NodeID
}

// treeWriter appends nodes to an arena in preorder.
type treeWriter struct {
	nodes []node // nodes[0] is unused
	stack []NodeID
	last  []NodeID // last child of each open node
	diags []Diagnostic
	lexed []Kind // token kinds as lexed, before any remapping
	// reparsers are the idle reparsers, which reparse reuses.
	reparsers []*reparser
	// noTrivia leaves out whitespace and comments (compile mode).
	noTrivia bool
}

// reparser is a builder and a parser over it, reused for every lazily
// collapsed node a Parser reparses: the builder keeps its slices' storage.
type reparser struct {
	b  builder
	kp *kotlinParsing
}

func (w *treeWriter) add(k Kind, start, end int32) NodeID {
	id := NodeID(len(w.nodes))
	n := node{kind: k, start: start, end: end}
	if d := len(w.stack); d > 0 {
		n.parent = w.stack[d-1]
		if prev := w.last[d-1]; prev != 0 {
			w.nodes[prev].nextSibling = id
			n.prevSibling = prev
		} else {
			w.nodes[n.parent].firstChild = id
		}
		w.last[d-1] = id
	}
	w.nodes = append(w.nodes, n)
	return id
}

func (w *treeWriter) open(k Kind, start int32) NodeID {
	id := w.add(k, start, start)
	w.stack = append(w.stack, id)
	w.last = append(w.last, 0)
	return id
}

func (w *treeWriter) close(end int32) {
	d := len(w.stack) - 1
	id := w.stack[d]
	w.nodes[id].end = end
	w.nodes[id].subtreeEnd = NodeID(len(w.nodes))
	w.stack = w.stack[:d]
	w.last = w.last[:d]
}

func (w *treeWriter) leaf(k Kind, start, end int32) {
	id := w.add(k, start, end)
	w.nodes[id].leaf = true
	w.nodes[id].subtreeEnd = id + 1
}

// leaves adds the tokens [from, to) of b as leaves, skipping empty ones
// as PsiBuilderImpl.insertLeaves does.
func (w *treeWriter) leaves(b *builder, from, to int) {
	for i := from; i < to; i++ {
		if s, e := b.starts[i], b.starts[i+1]; s < e && !(w.noTrivia && isWhitespaceOrComment(b.types[i])) {
			w.leaf(b.types[i], s, e)
		}
	}
}

func (w *treeWriter) syntaxError(start, end int32, msg string) {
	w.diags = append(w.diags, Diagnostic{Range: Range{Start: int(start), End: int(end)}, Code: "syntax_error", Message: msg})
}

// emit balances b's production list and appends its tree.
func (w *treeWriter) emit(b *builder) {
	b.compact()
	b.balanceWhiteSpaces()
	prods := b.prods
	tok := 0
	lastErr := -1  // PsiBuilderImpl.bind drops repeated error items at one token
	var pend []int // diagnostics of the open ERROR_ELEMENT markers
	for i := 0; i < len(prods); i++ {
		p := prods[i]
		md := &b.markers[p.m]
		at := int(p.lex)
		switch p.kind {
		case prodStart:
			w.leaves(b, tok, at)
			tok = at
			if md.flags&mCollapsed != 0 {
				j := i + 1
				for prods[j].m != p.m || prods[j].kind != prodDone {
					j++
				}
				end := int(prods[j].lex)
				if md.flags&mLazy != 0 {
					w.reparse(b, at, end, md.typ)
				} else {
					w.leaf(md.typ, b.starts[at], b.starts[end])
				}
				tok, i = end, j
				continue
			}
			k := md.typ
			if i == 0 && k == KindKT_FILE {
				k = KindFILE
			}
			w.open(k, b.starts[at])
			if k == KindERROR_ELEMENT {
				pend = append(pend, len(w.diags))
				w.syntaxError(b.starts[at], b.starts[at], b.msgOf(p.m))
			}
		case prodDone:
			if i == len(prods)-1 {
				at = b.n // the root keeps every token
			}
			w.leaves(b, tok, at)
			tok = at
			w.close(b.starts[at])
			if md.typ == KindERROR_ELEMENT {
				d := pend[len(pend)-1]
				pend = pend[:len(pend)-1]
				w.diags[d].Range.End = int(b.starts[at])
			}
		case prodError:
			w.leaves(b, tok, at)
			tok = at
			if at == lastErr {
				continue
			}
			lastErr = at
			s := b.starts[at]
			w.open(KindERROR_ELEMENT, s)
			w.close(s)
			w.syntaxError(s, s, b.msgOf(p.m))
		}
	}
}

// reparse expands a lazily collapsed BLOCK or LAMBDA_EXPRESSION over the
// tokens [lo, hi), as IntelliJ does when the chameleon is first opened:
// a fresh builder parses just those tokens, as lexed.
func (w *treeWriter) reparse(b *builder, lo, hi int, k Kind) {
	copy(b.types[lo:hi], w.lexed[b.base0+lo:b.base0+hi])
	var r *reparser
	if n := len(w.reparsers); n > 0 {
		r = w.reparsers[n-1]
		w.reparsers = w.reparsers[:n-1]
		// The parser's state is that of a new one: its patterns are reset
		// before each use, and the failed attempts are another builder's.
		clear(r.kp.failed)
	} else {
		r = &reparser{}
		r.kp = createForTopLevel(&r.b)
	}
	sb := &r.b
	sb.reset(b.src, b.types[lo:hi], b.starts[lo:hi+1], b.soft[lo:hi], true)
	sb.base0 = b.base0 + lo
	if k == KindBLOCK {
		r.kp.parseBlockExpression()
	} else {
		r.kp.parseLambdaExpression()
	}
	w.emit(sb)
	w.reparsers = append(w.reparsers, r)
}

// eventWriter writes a compile tree as psimode.Events, a compact tree in
// post-order, from the production list.
type eventWriter struct {
	ev     *psimode.Events
	srcLen int32
	stack  []int32  // the nodes whose parent hasn't ended
	open   []evOpen // the nodes not ended yet
	ends   []int32  // the end offsets of ev.Toks
	// empty are the empty nodes ended before the token after them was
	// written: their ranges are set at the end.
	empty []int32
}

type evOpen struct{ stack, tok int32 }

// leaf writes a leaf and its token.
func (w *eventWriter) leaf(k Kind, s, e int32) {
	ev := w.ev
	tok := int32(len(ev.Toks))
	w.stack = append(w.stack, int32(len(ev.Nodes)))
	ev.Nodes = append(ev.Nodes, psimode.Node{Kind: uint16(k), Leaf: true, Start: s, End: e, Tok: tok, ETok: tok + 1, Size: 1})
	ev.Toks = append(ev.Toks, s)
	w.ends = append(w.ends, e)
}

// leaves writes the tokens [from, to) of b, but trivia and empty ones.
func (w *eventWriter) leaves(b *builder, from, to int) {
	for i := from; i < to; i++ {
		s, e := b.starts[i], b.starts[i+1]
		if t := b.types[i]; s < e && !isWhitespaceOrComment(t) {
			w.leaf(t, s, e)
		}
	}
}

// node ends the node o of kind k: its children are the nodes on the
// stack since o.
func (w *eventWriter) node(k Kind, o evOpen) {
	ev := w.ev
	i := int32(len(ev.Nodes))
	kids := w.stack[o.stack:]
	n := psimode.Node{Kind: uint16(k), Tok: o.tok, ETok: o.tok, Kids: int32(len(ev.Kids)), NKids: int32(len(kids)), Size: 1}
	for _, c := range kids {
		kc := &ev.Nodes[c]
		kc.Parent, kc.Slot = i, int32(len(ev.Kids))
		n.Size += kc.Size
		ev.Kids = append(ev.Kids, c)
	}
	if len(kids) > 0 {
		n.ETok = ev.Nodes[kids[len(kids)-1]].ETok
	}
	switch {
	case n.ETok > n.Tok:
		n.Start, n.End = ev.Toks[n.Tok], w.ends[n.ETok-1]
	case int(n.Tok) < len(ev.Toks):
		n.Start, n.End = ev.Toks[n.Tok], ev.Toks[n.Tok]
	default:
		w.empty = append(w.empty, i)
	}
	w.stack = append(w.stack[:o.stack], i)
	ev.Nodes = append(ev.Nodes, n)
}

// emit writes b's production list, setting Bad at an error element.
func (w *eventWriter) emit(b *builder) {
	ev := w.ev
	prods := b.prods
	tok := 0
	for i := 0; i < len(prods); i++ {
		p := prods[i]
		if p.kind == prodDropped {
			continue
		}
		md := &b.markers[p.m]
		at := int(p.lex)
		switch p.kind {
		case prodStart:
			w.leaves(b, tok, at)
			tok = at
			if md.typ == KindERROR_ELEMENT || md.flags&mLazy != 0 {
				ev.Bad = true
				return
			}
			if md.flags&mCollapsed != 0 {
				j := i + 1
				for prods[j].m != p.m || prods[j].kind != prodDone {
					j++
				}
				end := int(prods[j].lex)
				// As treeWriter, even when empty.
				w.leaf(md.typ, b.starts[at], b.starts[end])
				tok, i = end, j
				continue
			}
			w.open = append(w.open, evOpen{stack: int32(len(w.stack)), tok: int32(len(ev.Toks))})
		case prodDone:
			if i == len(prods)-1 {
				at = b.n // the root keeps every token
			}
			w.leaves(b, tok, at)
			tok = at
			k := md.typ
			if i == len(prods)-1 && k == KindKT_FILE {
				k = KindFILE
			}
			o := w.open[len(w.open)-1]
			w.open = w.open[:len(w.open)-1]
			w.node(k, o)
		case prodError:
			ev.Bad = true
			return
		}
	}
	for _, i := range w.empty {
		n := &ev.Nodes[i]
		n.Start = w.srcLen
		if int(n.Tok) < len(ev.Toks) {
			n.Start = ev.Toks[n.Tok]
		}
		n.End = n.Start
	}
}

// sinkWriter gives a compile tree to a psimode.Sink in post-order, from
// the production list, as eventWriter writes it.
type sinkWriter struct {
	sink   psimode.Sink
	srcLen int32
	open   []sinkOpen // the nodes not ended yet
	// started is the number of open nodes that have a token: the others
	// are those after them.
	started int
	lastEnd int32 // the end of the last token given
	given   int32 // the items given and not taken
}

type sinkOpen struct {
	kids  int32 // the items given before the node
	start int32 // the start of its first token, once it has one
}

// leaf gives a token, the first of the open nodes that have none.
func (w *sinkWriter) leaf(k Kind, s, e int32) {
	for j := w.started; j < len(w.open); j++ {
		w.open[j].start = s
	}
	w.started = len(w.open)
	w.lastEnd = e
	w.given++
	w.sink.Leaf(uint16(k), s, e)
}

func (w *sinkWriter) leaves(b *builder, from, to int) {
	for i := from; i < to; i++ {
		s, e := b.starts[i], b.starts[i+1]
		if t := b.types[i]; s < e && !isWhitespaceOrComment(t) {
			w.leaf(t, s, e)
		}
	}
}

// emit gives b's production list to the sink. It returns false at an
// error element, or when the sink stops.
func (w *sinkWriter) emit(b *builder) bool {
	prods := b.prods
	tok := 0
	for i := 0; i < len(prods); i++ {
		p := prods[i]
		if p.kind == prodDropped {
			continue
		}
		md := &b.markers[p.m]
		at := int(p.lex)
		switch p.kind {
		case prodStart:
			w.leaves(b, tok, at)
			tok = at
			if md.typ == KindERROR_ELEMENT || md.flags&mLazy != 0 {
				return false
			}
			if md.flags&mCollapsed != 0 {
				j := i + 1
				for prods[j].m != p.m || prods[j].kind != prodDone {
					j++
				}
				end := int(prods[j].lex)
				w.leaf(md.typ, b.starts[at], b.starts[end])
				tok, i = end, j
				continue
			}
			w.open = append(w.open, sinkOpen{kids: w.given})
		case prodDone:
			if i == len(prods)-1 {
				at = b.n // the root keeps every token
			}
			w.leaves(b, tok, at)
			tok = at
			k := md.typ
			if i == len(prods)-1 && k == KindKT_FILE {
				k = KindFILE
			}
			o := w.open[len(w.open)-1]
			w.open = w.open[:len(w.open)-1]
			var s, e int32
			if w.started > len(w.open) {
				s, e = o.start, w.lastEnd
				w.started = len(w.open)
			} else {
				s = w.nextStart(b, at)
				e = s
			}
			kids := w.given - o.kids
			w.given = o.kids + 1
			if !w.sink.Node(uint16(k), kids, s, e) {
				return false
			}
		case prodError:
			return false
		}
	}
	return true
}

// nextStart returns the start of the first token from b's token at that
// is given as a leaf, or the end of the source.
func (w *sinkWriter) nextStart(b *builder, at int) int32 {
	for i := at; i < b.n; i++ {
		if s := b.starts[i]; s < b.starts[i+1] && !isWhitespaceOrComment(b.types[i]) {
			return s
		}
	}
	return w.srcLen
}

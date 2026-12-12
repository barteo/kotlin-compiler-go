package psi

// builder is a port of IntelliJ's PsiBuilderImpl combined with Kotlin's
// SemanticWhitespaceAwarePsiBuilderImpl (see THIRD_PARTY_NOTICES.md).
// The parser records a production list of start, done and error entries
// over the token array; balance and emit turn it into a tree.

// binderID names a WhitespacesAndCommentsBinder.
type binderID uint8

const (
	defaultLeftBinder  binderID = iota // bind no leading trivia
	defaultRightBinder                 // bind no trailing trivia
	precedingCommentsBinder
	precedingDocCommentsBinder
	trailingCommentsBinder
	precedingAllCommentsBinder
	trailingAllCommentsBinder
	doNotBindAnything
	bindFirstShebangWithWhitespaceOnly
	precedingAllBinder // BindAll(false)
	trailingAllBinder  // BindAll(true)
)

const (
	prodStart uint8 = iota
	prodDone
	prodError
	// prodDropped is a dropped marker's start, which Drop leaves in place
	// rather than moving every later production; emit removes it.
	prodDropped
)

// prod is one production entry.
type prod struct {
	m    int32 // marker index
	lex  int32 // lexeme index
	kind uint8
}

// markerData holds no pointers, so that the garbage collector needn't
// scan the marker list: error messages are in builder.msgs.
type markerData struct {
	typ       Kind
	left      binderID
	right     binderID
	collapsed bool
	lazy      bool  // collapsed lazily; reparsed when the tree is built
	start     int32 // lexeme index of the start production
	msg       int32 // 1 + the index in builder.msgs of an ERROR_ELEMENT's or error item's message, or 0
	// prod is the index the start production had when it was added;
	// Precede can since have moved it to a later index (startIndex).
	prod int32
}

// Marker is PsiBuilder.Marker.
type Marker struct {
	b *builder
	i int32
}

type builder struct {
	src    string
	types  []Kind  // token kinds; remapCurrentToken writes here
	starts []int32 // len(types)+1 token start offsets
	soft   []Kind  // the soft keyword each IDENTIFIER spells, or 0 (tokenize)
	n      int
	base0  int // index of types[0] in the whole file's token array

	cur int
	// st says whether the whitespace before cur has been skipped and
	// whether curTT is the current token's type. Whatever moves cur,
	// changes a token's kind or changes the joining mode forgets curTT,
	// and so does the start of a speculative parse, which must see every
	// read.
	st    curState
	curTT Kind

	markers []markerData
	prods   []prod
	msgs    []string // error messages (markerData.msg)

	// newlines and join are the stacks of the newline and complex-token
	// joining modes, whose tops are newlinesOn and joinOn.
	newlines []bool
	join     []bool

	newlinesOn, joinOn bool

	// lastPrecede is the highest marker index Precede made, or -1.
	lastPrecede int32

	// attempts counts the speculative parses running, and remaps holds the
	// token kinds they set, which a rollback keeps. readLo and readHi are
	// the range of tokens whose kinds were read.
	attempts       int
	remaps         []remap
	readLo, readHi int

	// lazyKind selects the reparse entry point for lazily collapsed nodes.
	lazy bool
}

func newBuilder(src string, types []Kind, starts []int32, soft []Kind, lazy bool) *builder {
	b := &builder{}
	b.reset(src, types, starts, soft, lazy)
	return b
}

// reset makes b a new builder over the tokens types, starts and soft of
// src, keeping the storage of the slices it grows.
func (b *builder) reset(src string, types []Kind, starts []int32, soft []Kind, lazy bool) {
	markers, prods, msgs, remaps := b.markers[:0], b.prods[:0], b.msgs, b.remaps[:0]
	newlines, join := append(b.newlines[:0], true), append(b.join[:0], true)
	clear(msgs)
	// About 1.5 markers and productions per token.
	if n := len(types) + len(types)/2 + 16; cap(markers) < n {
		markers = make([]markerData, 0, n)
		prods = make([]prod, 0, n)
	}
	*b = builder{
		src: src, types: types, starts: starts, soft: soft, n: len(types),
		markers: markers, prods: prods, msgs: msgs[:0], remaps: remaps,
		newlines: newlines, join: join, newlinesOn: true, joinOn: true, lazy: lazy, lastPrecede: -1,
	}
}

func isWhitespaceOrComment(k Kind) bool {
	return k == KindWHITE_SPACE || k == KindEOL_COMMENT || k == KindBLOCK_COMMENT || k == kDocComment || k == KindSHEBANG_COMMENT
}

// ---- PsiBuilderImpl ----

func (b *builder) skipWhitespace() {
	for b.cur < b.n && isWhitespaceOrComment(b.types[b.cur]) {
		b.cur++
		b.forget()
	}
}

func (b *builder) rawEOF() bool {
	if b.st == stUnchecked {
		b.st = stChecked
		b.skipWhitespace()
	}
	return b.cur >= b.n
}

func (b *builder) rawTokenType() Kind {
	if b.rawEOF() {
		return kNone
	}
	return b.kind(b.cur)
}

// kind is the kind of token i. In a speculative parse it widens the
// range of tokens read, which only try reads.
func (b *builder) kind(i int) Kind {
	if b.attempts > 0 {
		b.readLo = min(b.readLo, i)
		b.readHi = max(b.readHi, i)
	}
	return b.types[i]
}

func (b *builder) rawTokenText() (string, bool) {
	if b.rawEOF() {
		return "", false
	}
	return b.src[b.starts[b.cur]:b.starts[b.cur+1]], true
}

// softKeyword returns the soft keyword the current token spells, which
// matters when it is an IDENTIFIER: its text is that keyword's. It is 0
// at the end of input and for any other text.
func (b *builder) softKeyword() Kind {
	if b.rawEOF() {
		return 0
	}
	return b.soft[b.cur]
}

func (b *builder) rawAdvance() {
	if b.rawEOF() {
		return
	}
	b.st = stUnchecked
	b.cur++
}

func (b *builder) rawLookAhead(steps int) Kind {
	if b.rawEOF() {
		return kNone
	}
	cur := b.cur
	for steps > 0 {
		cur++
		for cur < b.n && isWhitespaceOrComment(b.types[cur]) {
			cur++
		}
		steps--
	}
	if cur < b.n {
		return b.kind(cur)
	}
	return kNone
}

func (b *builder) rawLookup(steps int) Kind {
	cur := b.cur + steps
	if cur >= 0 && cur < b.n {
		return b.kind(cur)
	}
	return kNone
}

func (b *builder) rawTokenTypeStart(steps int) int {
	cur := b.cur + steps
	if cur < 0 {
		return -1
	}
	if cur >= b.n {
		return int(b.starts[b.n])
	}
	return int(b.starts[cur])
}

func (b *builder) rawTokenIndex() int { return b.cur }

func (b *builder) currentOffset() int {
	if b.rawEOF() {
		return int(b.starts[b.n])
	}
	return int(b.starts[b.cur])
}

func (b *builder) remapCurrentToken(k Kind) {
	if b.cur < b.n {
		if b.attempts > 0 {
			b.remaps = append(b.remaps, remap{b.cur, b.types[b.cur], k})
		}
		b.types[b.cur] = k
		b.forget()
	}
}

// remap is a token's kind that remapCurrentToken set.
type remap struct {
	tok       int
	old, kind Kind
}

func (b *builder) originalText() string { return b.src }

func (b *builder) mark() Marker {
	if statsOn {
		stats.marks++
	}
	if b.anyLive() {
		b.skipWhitespace()
	}
	i := int32(len(b.markers))
	b.markers = append(b.markers, markerData{left: defaultLeftBinder, right: defaultRightBinder, start: int32(b.cur), prod: int32(len(b.prods))})
	b.prods = append(b.prods, prod{m: i, lex: int32(b.cur), kind: prodStart})
	return Marker{b, i}
}

// lastLive returns the index of the last production that isn't a
// dropped marker's, or -1.
func (b *builder) lastLive() int {
	i := len(b.prods) - 1
	for i >= 0 && b.prods[i].kind == prodDropped {
		i--
	}
	return i
}

// anyLive reports whether a production isn't a dropped marker's. The
// first is usually the file's.
func (b *builder) anyLive() bool {
	if len(b.prods) > 0 && b.prods[0].kind != prodDropped {
		return true
	}
	return b.lastLive() >= 0
}

// compact removes the dropped markers' productions.
func (b *builder) compact() {
	j := 0
	for _, p := range b.prods {
		if p.kind != prodDropped {
			b.prods[j] = p
			j++
		}
	}
	b.prods = b.prods[:j]
}

func (b *builder) error(msg string) {
	if l := b.lastLive(); l >= 0 {
		if last := b.prods[l]; last.kind == prodError && int(last.lex) == b.cur {
			return
		}
	}
	i := int32(len(b.markers))
	b.markers = append(b.markers, markerData{typ: KindERROR_ELEMENT, msg: b.addMsg(msg), right: defaultRightBinder})
	b.prods = append(b.prods, prod{m: i, lex: int32(b.cur), kind: prodError})
}

// isEmpty reports whether the tokens [from, to) are all trivia.
func (b *builder) isEmpty(from, to int) bool {
	for i := from; i < to; i++ {
		if !isWhitespaceOrComment(b.types[i]) {
			return false
		}
	}
	return true
}

func (b *builder) startIndex(m int32) int {
	// The start production is where it was added, or later by as many
	// productions as Precede has since inserted before it: nothing else
	// moves a live marker's start (Drop leaves a tombstone, and RollbackTo
	// removes only later productions).
	for i := int(b.markers[m].prod); i < len(b.prods); i++ {
		if p := b.prods[i]; p.m == m && p.kind == prodStart {
			return i
		}
	}
	panic("psi: marker not in production")
}

// Done is Marker.done.
func (m Marker) Done(k Kind) {
	d := &m.b.markers[m.i]
	d.typ = k
	// PsiBuilderImpl.processDone: an empty left-bound element binds to the
	// previous token. The left-bound types are the two Kotlin
	// KtLeftBoundNodeTypes and, since the IntelliJ platform bundled with
	// Kotlin 2.4, TokenType.ERROR_ELEMENT.
	if (k == KindCONSTRUCTOR_DELEGATION_CALL || k == KindCONSTRUCTOR_DELEGATION_REFERENCE || k == KindERROR_ELEMENT) && m.b.isEmpty(int(d.start), m.b.cur) {
		d.left = defaultRightBinder
	}
	m.b.prods = append(m.b.prods, prod{m: m.i, lex: int32(m.b.cur), kind: prodDone})
}

// Collapse is Marker.collapse: the marker becomes a leaf.
func (m Marker) Collapse(k Kind) {
	m.Done(k)
	if statsOn {
		stats.collapses++
	}
	m.b.markers[m.i].collapsed = true
	if m.b.lazy && (k == KindBLOCK || k == KindLAMBDA_EXPRESSION) {
		m.b.markers[m.i].lazy = true
	}
}

// Error is Marker.error: done as an ERROR_ELEMENT with a message.
func (m Marker) Error(msg string) {
	m.Done(KindERROR_ELEMENT)
	m.b.markers[m.i].msg = m.b.addMsg(msg)
}

// addMsg stores an error message for markerData.msg.
func (b *builder) addMsg(msg string) int32 {
	b.msgs = append(b.msgs, msg)
	return int32(len(b.msgs))
}

// msgOf returns the error message of marker data md.
func (b *builder) msgOf(md *markerData) string {
	if md.msg == 0 {
		return ""
	}
	return b.msgs[md.msg-1]
}

// Drop is Marker.drop.
func (m Marker) Drop() {
	if statsOn {
		statDrop()
	}
	i := m.b.startIndex(m.i)
	m.b.prods[i].kind = prodDropped
}

// RollbackTo is Marker.rollbackTo.
func (m Marker) RollbackTo() {
	i := m.b.startIndex(m.i)
	if statsOn {
		statRollback(m.b.cur - int(m.b.prods[i].lex))
	}
	m.b.cur = int(m.b.prods[i].lex)
	m.b.st = stChecked
	m.b.prods = m.b.prods[:i]
	// The productions left reference only older markers, unless Precede
	// placed a newer marker before m.
	if m.b.lastPrecede < m.i {
		m.b.markers = m.b.markers[:m.i]
	}
}

// Precede is Marker.precede.
func (m Marker) Precede() Marker {
	b := m.b
	if statsOn {
		stats.precedes++
	}
	i := b.startIndex(m.i)
	n := int32(len(b.markers))
	b.lastPrecede = n
	b.markers = append(b.markers, markerData{left: defaultLeftBinder, right: defaultRightBinder, start: b.prods[i].lex, prod: int32(i)})
	b.prods = append(b.prods, prod{})
	copy(b.prods[i+1:], b.prods[i:])
	b.prods[i] = prod{m: n, lex: b.prods[i+1].lex, kind: prodStart}
	return Marker{b, n}
}

// SetCustomEdgeTokenBinders is Marker.setCustomEdgeTokenBinders.
func (m Marker) SetCustomEdgeTokenBinders(left, right binderID) {
	m.b.markers[m.i].left = left
	m.b.markers[m.i].right = right
}

// ---- SemanticWhitespaceAwarePsiBuilderImpl ----

func (b *builder) newlineBeforeCurrentToken() bool {
	if !b.newlinesOn {
		return false
	}
	if b.rawEOF() {
		return true
	}
	for i := 1; b.cur-i >= 0; i++ {
		t := b.types[b.cur-i]
		if t == KindBLOCK_COMMENT || t == kDocComment || t == KindEOL_COMMENT || t == KindSHEBANG_COMMENT {
			continue
		}
		if t != KindWHITE_SPACE {
			break
		}
		for j := b.starts[b.cur-i]; j < b.starts[b.cur-i+1]; j++ {
			if b.src[j] == '\n' {
				return true
			}
		}
	}
	return false
}

func (b *builder) disableNewlines() { b.newlines = append(b.newlines, false); b.newlinesOn = false }
func (b *builder) enableNewlines()  { b.newlines = append(b.newlines, true); b.newlinesOn = true }
func (b *builder) restoreNewlinesState() {
	b.newlines = b.newlines[:len(b.newlines)-1]
	b.newlinesOn = b.newlines[len(b.newlines)-1]
}

func (b *builder) disableJoiningComplexTokens() {
	b.join = append(b.join, false)
	b.joinOn = false
	b.forget()
}

func (b *builder) enableJoiningComplexTokens() {
	b.join = append(b.join, true)
	b.joinOn = true
	b.forget()
}

func (b *builder) restoreJoiningComplexTokensState() {
	b.join = b.join[:len(b.join)-1]
	b.joinOn = b.join[len(b.join)-1]
	b.forget()
}

func (b *builder) joining() bool { return b.joinOn }

func isComplexToken(k Kind) bool {
	return k == KindSAFE_ACCESS || k == KindERROR_SAFE_ACCESS || k == KindELVIS || k == KindEXCLEXCL
}

func (b *builder) joinedTokenType(raw Kind, steps int) Kind {
	switch raw {
	case KindQUEST:
		switch b.rawLookup(steps) {
		case KindDOT:
			return KindSAFE_ACCESS
		case KindCOLON:
			return KindELVIS
		}
	case KindOR:
		if b.rawLookup(steps) == KindDOT {
			return KindERROR_SAFE_ACCESS
		}
	case KindEXCL:
		if b.rawLookup(steps) == KindEXCL {
			return KindEXCLEXCL
		}
	}
	return raw
}

func (b *builder) tokenType() Kind {
	if statsOn {
		stats.tokenTypes++
	}
	if b.st >= stKnown {
		return b.curTT
	}
	return b.tokenTypeSlow()
}

func (b *builder) tokenTypeSlow() Kind {
	t := b.rawTokenType()
	if b.joinOn {
		t = b.joinedTokenType(t, 1)
	}
	b.curTT, b.st = t, stKnown
	if b.cur < b.n && !isComplexToken(t) {
		b.st = stSimple
	}
	return t
}

// curState says what the builder knows of the current token.
type curState uint8

const (
	stUnchecked curState = iota // cur may be whitespace to skip
	stChecked                   // cur is past the whitespace (or at whitespace a rollback returned to)
	stKnown                     // and curTT is its type
	// stSimple: and advancing moves to the next token, as the current
	// one isn't joined and isn't the end of input.
	stSimple
)

// forget forgets the current token's type.
func (b *builder) forget() {
	if b.st > stChecked {
		b.st = stChecked
	}
}

func (b *builder) advanceLexer() {
	if !b.joining() {
		b.rawAdvance()
		return
	}
	if t := b.tokenType(); isComplexToken(t) {
		m := b.mark()
		b.rawAdvance()
		b.rawAdvance()
		m.Collapse(t)
	} else {
		b.rawAdvance()
	}
}

func (b *builder) tokenText() (string, bool) {
	if !b.joining() {
		return b.rawTokenText()
	}
	switch b.tokenType() {
	case KindELVIS:
		return "?:", true
	case KindSAFE_ACCESS:
		return "?.", true
	case KindERROR_SAFE_ACCESS:
		return "|.", true
	}
	return b.rawTokenText()
}

func (b *builder) lookAhead(steps int) Kind {
	if !b.joining() {
		return b.rawLookAhead(steps)
	}
	if isComplexToken(b.tokenType()) {
		return b.rawLookAhead(steps + 1)
	}
	return b.joinedTokenType(b.rawLookAhead(steps), 2)
}

func (b *builder) eof() bool { return b.rawEOF() }

// ---- builder views ----

// psiBuilder is SemanticWhitespaceAwarePsiBuilder. The truncated and
// by-clause adapters override parts of it.
type psiBuilder interface {
	base() *builder
	mark() Marker
	error(msg string)
	tokenType() Kind
	tokenText() (string, bool)
	softKeyword() Kind
	advanceLexer()
	eof() bool
	lookAhead(steps int) Kind
	rawLookup(steps int) Kind
	rawTokenTypeStart(steps int) int
	rawTokenIndex() int
	currentOffset() int
	remapCurrentToken(k Kind)
	originalText() string
	newlineBeforeCurrentToken() bool
	disableNewlines()
	enableNewlines()
	restoreNewlinesState()
	disableJoiningComplexTokens()
	enableJoiningComplexTokens()
	restoreJoiningComplexTokensState()
}

func (b *builder) base() *builder { return b }

// truncatedBuilder is TruncatedSemanticWhitespaceAwarePsiBuilder: input
// ends at eofPos.
type truncatedBuilder struct {
	psiBuilder
	eofPos int
}

func (t *truncatedBuilder) beyond(off int) bool { return t.eofPos >= 0 && off >= t.eofPos }

func (t *truncatedBuilder) eof() bool {
	return t.psiBuilder.eof() || t.beyond(t.currentOffset())
}

func (t *truncatedBuilder) tokenText() (string, bool) {
	if t.eof() {
		return "", false
	}
	return t.psiBuilder.tokenText()
}

func (t *truncatedBuilder) softKeyword() Kind {
	if t.eof() {
		return 0
	}
	return t.psiBuilder.softKeyword()
}

func (t *truncatedBuilder) tokenType() Kind {
	if t.eof() {
		return kNone
	}
	return t.psiBuilder.tokenType()
}

func (t *truncatedBuilder) lookAhead(steps int) Kind {
	if t.eof() {
		return kNone
	}
	cur := 0
	for steps > 0 {
		cur++
		r := t.rawLookup(cur)
		for r != kNone && isWhitespaceOrComment(r) {
			cur++
			r = t.rawLookup(cur)
		}
		steps--
	}
	if t.beyond(t.rawTokenTypeStart(cur)) {
		return kNone
	}
	return t.rawLookup(cur)
}

// byClauseBuilder is SemanticWhitespaceAwarePsiBuilderForByClause.
type byClauseBuilder struct {
	psiBuilder
	stackSize int
}

func (c *byClauseBuilder) disableNewlines()      { c.psiBuilder.disableNewlines(); c.stackSize++ }
func (c *byClauseBuilder) enableNewlines()       { c.psiBuilder.enableNewlines(); c.stackSize++ }
func (c *byClauseBuilder) restoreNewlinesState() { c.psiBuilder.restoreNewlinesState(); c.stackSize-- }

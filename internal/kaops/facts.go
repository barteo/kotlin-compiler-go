package kaops

import (
	"strconv"
	"strings"
	"sync"

	"github.com/barteo/kotlin-compiler-go/analysis"
	"github.com/barteo/kotlin-compiler-go/analysis/ka"
	"github.com/barteo/kotlin-compiler-go/internal/kcabi"
	"github.com/barteo/kotlin-compiler-go/internal/kcabi/wire"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The facts of a model (OpKaFacts), for a linter: what
// package analysis resolved in the sources' code, keyed by psi node. The
// layouts below are mirrored by jvm/kc-aa's KcFacts.
//
// OpKaFacts: model:Int file:Uint → status:Uint types symbols facts
//
//	types   = n:Uint type*n
//	type    = name:String classID:String tflags:Uint owner:elem projection:Uint
//	          n:Uint arg:Uint*n m:Uint supertype:String*m
//	symbols = n:Uint symbol*n
//	symbol  = id:Uint kind:Uint name:String qualifiedName:String owner:String
//	          type:opt declaration:elem n:Uint supertype:String*n sflags:Uint
//	facts   = n:Uint fact*n
//	fact    = node:Uint mask:Uint field*
//	call    = name:String ownerClassID:String declaration:elem cflags:Uint
//	          declaredReceiver:opt receiver:opt implicitReceiver:elem n:Uint param*n
//	          m:Uint argument:Int*m returnType:opt declaredReturnType:opt
//	          typeParameters:Uint k:Uint typeParameterName:String*k
//	          annotations ownerAnnotations packageAnnotations
//	          j:Uint target:call*j
//	param   = type:Uint name:String pflags:Uint
//	elem    = file:Uint [node:Uint]
//	opt     = Uint
//
// status is the file's ka.FactStatus: 0 none, 1 complete, 2 partial (the
// checker found errors in the file, and the facts are what it resolved
// despite them: a node without a fact is unknown, not absent).
//
// It returns package analysis's facts of the Kotlin file at index file of
// the model's files (those of an OpenFacts session's update, facts true in
// OpKaOpen's config), in node order, with the types they use and the symbols they name. A
// type's arguments are indices of types before it; an opt is 0 for none
// or a type's index plus one. An elem's file is 0 for none, and
// otherwise the index of a file plus one, followed by the node.
// annotations are n:Uint name:String*n.
//
// A fact's mask says which fields follow, in this order: 1 role:Uint
// (1 declaration, 2 reference, 3 expression), 2 type:Uint, 4 symbol:Uint,
// 8 call, 16 builtin:String, 32 importableName:String, 64 package:String,
// 128 when (exhaustive:Bool category:String n:Uint missing:String*n),
// 256 nonNullLeftSubtypeRight:Bool, 512 lambdaParameters (n:Uint
// symbol:Uint*n), 1024 returnTarget:elem, 2048 receiverTarget:elem,
// 4096 implicitReceiver:elem, 8192 delegateType:Uint, 16384
// delegatedCalls (n:Uint call*n), 32768 accessors (n:Uint call*n),
// 65536 deprecated:String, 131072 flags:Uint, 262144 operatorCalls
// (n:Uint call*n).
//
// The bit sets: tflags 1 nullable, 2 marked nullable, 4 platform,
// 8 parameter, 16 SAM, 32 suspend, 64 a function type's receiver, 128
// an error type (what kc couldn't resolve, in a file with errors);
// projection 0 none, 1 in, 2 out, 3 star;
// a symbol's kind 1 class, 2 function, 3 constructor, 4 property, 5 local,
// 6 parameter; sflags 1 shadowed, 2 has abstract members, 4 has concrete
// members, 8 has an abstract superclass; cflags 1 extension, 2 suspend,
// 4 inline, 8 operator, 16 from Java, 32 stable names, 64 value
// invocation, 128 substituted, 256 implicit invoke, 512 error call; pflags 1 vararg, 2 crossinline, 4 noinline; a fact's flags
// 1 classifier, 2 flow non-null, 4 definitely non-null, 8 impossible
// cast, 16 used as expression, 32 unreachable, 64 suspend operation,
// 128 implicit parameter, 256 unresolved (analysis.Fact.Unresolved: a
// name the checker couldn't resolve, its call, or the qualified
// expression it ends).
//
//
// A model of a session without facts has none: each file's status is 0
// and its list empty. Errors in the sources don't stop the facts, as
// they don't stop package analysis's: only a file with a syntax error or
// an unsupported feature has none (ka.FactStatus).

// result is what encoding a model's facts needs: its symbols and its
// files' indexes. A file's facts are made when it is encoded (fileFacts).
type result struct {
	model   *ka.Model
	symbols []analysis.Symbol // by ID-1; the analysis's own, read only
	files   map[psi.SnapshotID]int
}

// fileFacts returns the facts of the model's file i: the analysis's own,
// read only, made for this call and not kept.
func (r *result) fileFacts(i int) []*analysis.Fact {
	if r.model.Facts == nil {
		return nil
	}
	return r.model.Facts.SharedFacts(r.model.Files[i].Snapshot.ID())
}

// results are the models' results, made on their first OpKaFacts and
// dropped when they are closed.
var results struct {
	mu sync.Mutex
	m  map[*ka.Model]*result
}

// factsOf returns m's result. It keeps it for m's next OpKaFacts unless
// live, if not nil, reports that m is closed: OpKaClose deletes the handle
// before it drops the result (dropFacts), so a model closed while its
// result was being made isn't kept for good.
func factsOf(m *ka.Model, live func() bool) *result {
	results.mu.Lock()
	defer results.mu.Unlock()
	if r, ok := results.m[m]; ok {
		return r
	}
	out := &result{model: m, files: map[psi.SnapshotID]int{}}
	for i, f := range m.Files {
		out.files[f.Snapshot.ID()] = i
	}
	// The analysis's own symbols, not Data's copies: they are only read.
	out.symbols = m.Facts.SharedSymbols()
	if live != nil && !live() {
		return out
	}
	if results.m == nil {
		results.m = map[*ka.Model]*result{}
	}
	results.m[m] = out
	return out
}

// dropFacts forgets m's result.
func dropFacts(m *ka.Model) {
	results.mu.Lock()
	delete(results.m, m)
	results.mu.Unlock()
}

func factsOp(req []byte) ([]byte, error) {
	r := wire.NewReader(req)
	h := kcabi.Handle(r.Int())
	i := int(r.Uint())
	if err := r.Err(); err != nil {
		return nil, err
	}
	m, err := kcabi.Get[*ka.Model](&handles, h)
	if err != nil {
		return nil, err
	}
	res := factsOf(m, func() bool {
		x, err := handles.Get(h)
		return err == nil && x == any(m)
	})
	if i < 0 || i >= len(m.Files) {
		return nil, errBadFile(i)
	}
	return encodeFile(res, uint64(m.Files[i].Facts), res.fileFacts(i)), nil
}

type errBadFile int

func (e errBadFile) Error() string { return "kaops: no file " + strconv.Itoa(int(e)) }

// encoder writes a file's facts. Types are written to their own table
// first, so the facts, calls and symbols are encoded into body and refer
// to types by index.
type encoder struct {
	res   *result
	types wire.Writer
	nType int
	index map[string]int // type key → index
	body  wire.Writer
}

func encodeFile(res *result, status uint64, facts []*analysis.Fact) []byte {
	e := &encoder{res: res, index: map[string]int{}}
	// The symbols the facts name.
	seen := map[uint32]bool{}
	var syms []uint32
	add := func(id uint32) {
		if id != 0 && !seen[id] {
			seen[id] = true
			syms = append(syms, id)
		}
	}
	for i := range facts {
		add(facts[i].Symbol)
		for _, id := range facts[i].LambdaParameters {
			add(id)
		}
	}
	var symw wire.Writer
	symw.Uint(uint64(len(syms)))
	for _, id := range syms {
		e.symbol(&symw, id)
	}
	e.body.Uint(uint64(len(facts)))
	for i := range facts {
		e.fact(facts[i])
	}
	var w wire.Writer
	w.Uint(status)
	w.Uint(uint64(e.nType))
	out := append(w.Message(), e.types.Message()...)
	out = append(out, symw.Message()...)
	return append(out, e.body.Message()...)
}

var symbolKinds = map[string]uint64{"class": 1, "function": 2, "constructor": 3, "property": 4, "local": 5, "parameter": 6}

func (e *encoder) symbol(w *wire.Writer, id uint32) {
	var s analysis.Symbol
	if int(id) <= len(e.res.symbols) {
		s = e.res.symbols[id-1]
	}
	w.Uint(uint64(id))
	w.Uint(symbolKinds[s.Kind])
	w.String(s.Name)
	w.String(s.QualifiedName)
	w.String(s.Owner)
	if s.Kind == "" {
		w.Uint(0)
	} else {
		w.Uint(e.opt(&s.Type))
	}
	e.elem(w, s.Declaration)
	strs(w, s.Supertypes)
	w.Uint(bits(s.Shadowed, s.HasAbstractMembers, s.HasConcreteMembers, s.HasAbstractSuperclass))
}

func (e *encoder) fact(f *analysis.Fact) {
	w := &e.body
	var mask uint64
	set := func(bit int, on bool) {
		if on {
			mask |= 1 << bit
		}
	}
	var role uint64
	switch f.Role {
	case "declaration":
		role = 1
	case "reference":
		role = 2
	case "expression":
		role = 3
	}
	flags := bits(f.Classifier, f.FlowNonNull, f.DefinitelyNonNull, f.ImpossibleCast, f.UsedAsExpression, f.Unreachable, f.SuspendOperation, f.ImplicitParameter, f.Unresolved)
	set(0, role != 0)
	set(1, f.Type != nil)
	set(2, f.Symbol != 0)
	set(3, f.Call != nil)
	set(4, f.Builtin != "")
	set(5, f.ImportableName != "")
	set(6, f.Package != "")
	set(7, f.When != nil)
	set(8, f.NonNullLeftSubtypeRight != nil)
	set(9, len(f.LambdaParameters) > 0)
	set(10, f.ReturnTarget != nil)
	set(11, f.ReceiverTarget != nil)
	set(12, f.ImplicitReceiver != nil)
	set(13, f.DelegateType != nil)
	set(14, len(f.DelegatedCalls) > 0)
	set(15, len(f.Accessors) > 0)
	set(16, f.Deprecated != nil)
	set(17, flags != 0)
	set(18, len(f.OperatorCalls) > 0)
	// Types first: the type table must be complete before the body
	// refers to it, and interning is idempotent, so the fact's types are
	// interned as they are written.
	w.Uint(uint64(f.Element.Node))
	w.Uint(mask)
	if role != 0 {
		w.Uint(role)
	}
	if f.Type != nil {
		w.Uint(uint64(e.typ(f.Type)))
	}
	if f.Symbol != 0 {
		w.Uint(uint64(f.Symbol))
	}
	if f.Call != nil {
		e.call(f.Call)
	}
	if f.Builtin != "" {
		w.String(f.Builtin)
	}
	if f.ImportableName != "" {
		w.String(f.ImportableName)
	}
	if f.Package != "" {
		w.String(f.Package)
	}
	if f.When != nil {
		w.Bool(f.When.Exhaustive)
		w.String(f.When.Category)
		strs(w, f.When.Missing)
	}
	if f.NonNullLeftSubtypeRight != nil {
		w.Bool(*f.NonNullLeftSubtypeRight)
	}
	if len(f.LambdaParameters) > 0 {
		w.Uint(uint64(len(f.LambdaParameters)))
		for _, id := range f.LambdaParameters {
			w.Uint(uint64(id))
		}
	}
	if f.ReturnTarget != nil {
		e.elem(w, f.ReturnTarget)
	}
	if f.ReceiverTarget != nil {
		e.elem(w, f.ReceiverTarget)
	}
	if f.ImplicitReceiver != nil {
		e.elem(w, f.ImplicitReceiver)
	}
	if f.DelegateType != nil {
		w.Uint(uint64(e.typ(f.DelegateType)))
	}
	if len(f.DelegatedCalls) > 0 {
		w.Uint(uint64(len(f.DelegatedCalls)))
		for i := range f.DelegatedCalls {
			e.call(&f.DelegatedCalls[i])
		}
	}
	if len(f.Accessors) > 0 {
		w.Uint(uint64(len(f.Accessors)))
		for i := range f.Accessors {
			e.call(&f.Accessors[i])
		}
	}
	if f.Deprecated != nil {
		w.String(*f.Deprecated)
	}
	if flags != 0 {
		w.Uint(flags)
	}
	if len(f.OperatorCalls) > 0 {
		w.Uint(uint64(len(f.OperatorCalls)))
		for i := range f.OperatorCalls {
			e.call(&f.OperatorCalls[i])
		}
	}
}

func (e *encoder) call(c *analysis.Call) {
	w := &e.body
	w.String(c.Name)
	w.String(c.OwnerClassID)
	e.elem(w, c.Declaration)
	w.Uint(bits(c.Extension, c.Suspend, c.Inline, c.Operator, c.FromJava, c.StableNames, c.ValueInvocation, c.Substituted, c.ImplicitInvoke, c.ErrorCall))
	w.Uint(e.opt(c.DeclaredReceiver))
	w.Uint(e.opt(c.Receiver))
	e.elem(w, c.ImplicitReceiver)
	w.Uint(uint64(len(c.Parameters)))
	for i := range c.Parameters {
		w.Uint(uint64(e.typ(&c.Parameters[i])))
		w.String(at(c.ParameterNames, i))
		w.Uint(bits(atBool(c.Varargs, i), atBool(c.Crossinline, i), atBool(c.Noinline, i)))
	}
	w.Uint(uint64(len(c.ArgumentMapping)))
	for _, p := range c.ArgumentMapping {
		w.Int(int64(p))
	}
	w.Uint(e.opt(c.ReturnType))
	w.Uint(e.opt(c.DeclaredReturnType))
	w.Uint(uint64(max(c.TypeParameters, 0)))
	strs(w, c.TypeParameterNames)
	strs(w, c.Annotations)
	strs(w, c.OwnerAnnotations)
	strs(w, c.PackageAnnotations)
	w.Uint(uint64(len(c.Targets)))
	for i := range c.Targets {
		e.call(&c.Targets[i])
	}
}

// opt returns 0 for no type, or the index of t plus one.
func (e *encoder) opt(t *analysis.Type) uint64 {
	if t == nil {
		return 0
	}
	return uint64(e.typ(t)) + 1
}

// typ returns the index of t in the type table, adding it and its
// arguments if they aren't there yet.
func (e *encoder) typ(t *analysis.Type) int {
	key := typeKey(t)
	if i, ok := e.index[key]; ok {
		return i
	}
	args := make([]int, len(t.Arguments))
	for i := range t.Arguments {
		args[i] = e.typ(&t.Arguments[i])
	}
	w := &e.types
	w.String(t.Name)
	w.String(t.ClassID)
	w.Uint(bits(t.Nullable, t.MarkedNullable, t.Platform, t.Parameter, t.SAM, t.Suspend, t.Receiver, t.Error))
	e.elem(w, t.ParameterOwner)
	w.Uint(map[string]uint64{"in": 1, "out": 2, "*": 3}[t.Projection])
	w.Uint(uint64(len(args)))
	for _, a := range args {
		w.Uint(uint64(a))
	}
	strs(w, t.Supertypes)
	i := e.nType
	e.nType++
	e.index[key] = i
	return i
}

func typeKey(t *analysis.Type) string {
	var b strings.Builder
	var walk func(t *analysis.Type)
	walk = func(t *analysis.Type) {
		b.WriteString(t.Name)
		b.WriteByte(0)
		b.WriteString(t.ClassID)
		b.WriteByte(0)
		b.WriteString(strconv.FormatUint(bits(t.Nullable, t.MarkedNullable, t.Platform, t.Parameter, t.SAM, t.Suspend, t.Receiver, t.Error), 10))
		if o := t.ParameterOwner; o != nil {
			b.WriteString("@" + strconv.Itoa(int(o.Snapshot)) + ":" + strconv.Itoa(int(o.Node)))
		}
		b.WriteString(t.Projection)
		b.WriteByte('<')
		for i := range t.Arguments {
			walk(&t.Arguments[i])
			b.WriteByte(',')
		}
		b.WriteByte('>')
		for _, s := range t.Supertypes {
			b.WriteString(s)
			b.WriteByte(';')
		}
	}
	walk(t)
	return b.String()
}

// elem writes the element id names: its file's index plus one and its
// node, or 0 for none or an element outside the analyzed files.
func (e *encoder) elem(w *wire.Writer, id *analysis.ElementID) {
	i, ok := 0, false
	if id != nil {
		i, ok = e.res.files[id.Snapshot]
	}
	if !ok {
		w.Uint(0)
		return
	}
	w.Uint(uint64(i) + 1)
	w.Uint(uint64(id.Node))
}

func strs(w *wire.Writer, ss []string) {
	w.Uint(uint64(len(ss)))
	for _, s := range ss {
		w.String(s)
	}
}

// bits returns a bit set with bit i set for each true bs[i].
func bits(bs ...bool) uint64 {
	var x uint64
	for i, b := range bs {
		if b {
			x |= 1 << i
		}
	}
	return x
}

func at(ss []string, i int) string {
	if i < len(ss) {
		return ss[i]
	}
	return ""
}

func atBool(bs []bool, i int) bool { return i < len(bs) && bs[i] }

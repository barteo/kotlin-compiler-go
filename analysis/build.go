package analysis

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/barteo/kotlin-compiler-go/internal/check"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/driver"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// analyze lowers, checks and exports the facts of snapshots.
func analyze(ctx context.Context, cfg Config, snaps []*psi.Snapshot) (*Result, error) {
	jobs := max(cfg.Jobs, 1)
	n := len(snaps)
	files := make([]*syntax.File, n)
	provs := make([]*lower.Provenance, n)
	errLists := make([][]*syntax.Error, n)
	parallel(n, jobs, func(i int) {
		files[i], provs[i], errLists[i] = lower.File(snaps[i])
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	res := &Result{}
	for i, es := range errLists {
		for _, e := range es {
			res.diags = append(res.diags, diagnostic(snaps[i].Path(), e))
		}
	}
	if len(res.diags) > 0 {
		return res, nil
	}
	if d := duplicateClasses(files); d != nil {
		res.diags = append(res.diags, *d)
		return res, nil
	}

	cp, lib, err := driver.OpenLibrary(driver.Options{
		JDKHome: cfg.JDKHome, NoJDK: cfg.NoJDK, ClassPath: cfg.ClassPath,
		ModuleName: cfg.ModuleName, JVMDefaultCompat: true, Jobs: jobs, OptIns: cfg.OptIns,
	})
	if err != nil {
		return nil, fmt.Errorf("analysis: %w", err)
	}
	defer cp.Close()
	rec := newRecorder()
	// The errors only: the analysis reports no warnings.
	mode, _ := check.ParseAPIMode(cfg.ExplicitAPIMode)
	errs, err := check.CheckOptions(ctx, files, lib, jobs, rec, check.Options{ExplicitAPI: mode, DeadCode: true})
	if err != nil {
		return nil, err
	}
	unsupported := false
	for _, e := range errs {
		res.diags = append(res.diags, diagnostic(e.File, e))
		unsupported = unsupported || e.Feature != ""
	}
	if unsupported {
		return res, nil
	}

	b := newBuilder(res, snaps, files, provs, rec)
	b.cp = cp
	b.setErrors(errs)
	b.build()
	return res, nil
}

func parallel(n, jobs int, fn func(i int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(jobs, n) {
		wg.Go(func() {
			for i := range next {
				fn(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

func diagnostic(path string, e *syntax.Error) Diagnostic {
	if e.File != "" {
		path = e.File
	}
	code := "source_error"
	if e.Feature != "" {
		code = "unsupported:" + e.Feature
	}
	return Diagnostic{Path: path, Line: e.Pos.Line, Column: e.Pos.Col, Code: code, Severity: e.Severity.String(), Name: e.Name, Message: e.Msg}
}

// duplicateClasses reports two files with the same facade class, which
// the checker assumes there aren't.
func duplicateClasses(files []*syntax.File) *Diagnostic {
	classes := map[string]string{}
	multifile := map[string]bool{}
	for _, f := range files {
		if !f.HasFacade() {
			continue
		}
		if prev, dup := classes[f.Class()]; dup {
			return &Diagnostic{Path: f.Path, Line: 1, Column: 1, Code: "source_error", Severity: "error",
				Message: fmt.Sprintf("duplicate JVM class name %s (also from %s)", f.Class(), prev)}
		}
		classes[f.Class()] = f.Path
		if f.Part != "" {
			multifile[f.Facade] = true
		}
	}
	for name := range multifile {
		if prev, dup := classes[name]; dup {
			return &Diagnostic{Path: prev, Line: 1, Column: 1, Code: "source_error", Severity: "error",
				Message: fmt.Sprintf("duplicate JVM class name %s (also a multi-file class)", name)}
		}
	}
	return nil
}

type whenReport struct{ exhaustive, used bool }

func newRecorder() *recorder {
	return &recorder{when: map[*syntax.When]whenReport{}, stmt: map[syntax.Stmt]bool{}, unreachable: map[syntax.Stmt]bool{}, dead: map[any]bool{}, annots: map[*syntax.File]map[syntax.Pos]*types.ClassSym{}, elvis: map[*syntax.Binary]bool{}, typeRefs: map[*syntax.TypeRef]types.Type{}, annotClass: map[*syntax.Annotation]*types.ClassSym{}, stmtTypes: map[syntax.Expr]types.Type{}, aliases: map[any]*types.AliasSym{}, memberImports: map[*syntax.Import]any{}}
}

// recorder keeps what the checker reports, the last report of each node.
type recorder struct {
	mu sync.Mutex
	// lookups are the names each file looked up (check.LookupRecorder),
	// for a Session's incremental updates.
	lookups map[*syntax.File][]lookup
	// overridden returns the functions a method overrides, directly.
	overridden  func(*types.FunSym) []*types.FunSym
	when        map[*syntax.When]whenReport
	stmt        map[syntax.Stmt]bool
	unreachable map[syntax.Stmt]bool
	// dead is the code the checker judged can't run, as kotlinc's extra
	// UnreachableCodeChecker reports it (check.Options.DeadCode).
	dead map[any]bool
	// annots are the classes of each file's annotations, by position.
	annots map[*syntax.File]map[syntax.Pos]*types.ClassSym
	elvis  map[*syntax.Binary]bool
	// typeRefs are the types of the type references the checker resolved.
	typeRefs map[*syntax.TypeRef]types.Type
	// annotClass are the classes of the annotations, by annotation.
	annotClass map[*syntax.Annotation]*types.ClassSym
	// stmtTypes are the types of the ifs, whens and trys used as
	// statements.
	stmtTypes map[syntax.Expr]types.Type
	// aliases are the typealiases type references and constructor calls
	// name.
	aliases map[any]*types.AliasSym
	// memberImports are the members explicit imports of members name.
	memberImports map[*syntax.Import]any
}

// Alias implements check.AliasRecorder.
func (r *recorder) Alias(x any, a *types.AliasSym) {
	r.mu.Lock()
	r.aliases[x] = a
	r.mu.Unlock()
}

// MemberImport implements check.ImportRecorder.
func (r *recorder) MemberImport(imp *syntax.Import, sym any) {
	r.mu.Lock()
	r.memberImports[imp] = sym
	r.mu.Unlock()
}

// aliasFQ returns the fully qualified name of a typealias.
func aliasFQ(a *types.AliasSym) string {
	if a.Outer != nil {
		return classFQ(a.Outer) + "." + a.Name
	}
	return qualify(a.Pkg, a.Name)
}

func (r *recorder) StmtType(x syntax.Expr, t types.Type) {
	r.mu.Lock()
	r.stmtTypes[x] = t
	r.mu.Unlock()
}

func (r *recorder) When(x *syntax.When, exhaustive, valueUsed bool) {
	r.mu.Lock()
	r.when[x] = whenReport{exhaustive, valueUsed}
	r.mu.Unlock()
}

func (r *recorder) Stmt(s syntax.Stmt, valueUsed bool) {
	r.mu.Lock()
	r.stmt[s] = valueUsed
	r.mu.Unlock()
}

func (r *recorder) Unreachable(s syntax.Stmt) {
	r.mu.Lock()
	r.unreachable[s] = true
	r.mu.Unlock()
}

// DeadCode implements check.DeadCodeRecorder.
func (r *recorder) DeadCode(n any) {
	r.mu.Lock()
	r.dead[n] = true
	r.mu.Unlock()
}

func (r *recorder) Elvis(x *syntax.Binary, nonNullLeftSubtypeRight bool) {
	r.mu.Lock()
	r.elvis[x] = nonNullLeftSubtypeRight
	r.mu.Unlock()
}

func (r *recorder) TypeRef(ref *syntax.TypeRef, t types.Type) {
	r.mu.Lock()
	r.typeRefs[ref] = t
	r.mu.Unlock()
}

func (r *recorder) Annotation(f *syntax.File, a *syntax.Annotation, cls *types.ClassSym) {
	r.mu.Lock()
	m := r.annots[f]
	if m == nil {
		m = map[syntax.Pos]*types.ClassSym{}
		r.annots[f] = m
	}
	m[a.P] = cls
	r.annotClass[a] = cls
	r.mu.Unlock()
}

// builder walks the checked AST and writes facts on the psi nodes it was
// lowered from.
type builder struct {
	res   *Result
	snaps []*psi.Snapshot
	files []*syntax.File
	provs []*lower.Provenance
	rec   *recorder
	where map[any]ElementID // AST nodes' psi nodes
	// snapAt are the snapshots by ID.
	snapAt map[psi.SnapshotID]*psi.Snapshot
	cv     converter

	// names are the fully qualified names of the functions the checker
	// makes up for the standard library's preconditions.
	names map[*types.FunSym]string

	// cp is the class path, and pkgAnnots the annotations of its
	// packages, by internal name, as their package-info classes keep.
	cp        *classpath.Path
	pkgAnnots map[string][]string

	symIDs map[any]uint32
	syms   []any // *types.VarSym, *types.FunSym or *types.ClassSym, by ID-1

	// facts are the facts found of the file built, cur, by element,
	// which build stores in the Result's files; slab allocates them.
	// pending are facts of files built later, set building others.
	facts   map[ElementID]*Fact
	cur     psi.SnapshotID
	slab    factSlab
	pending map[psi.SnapshotID]map[ElementID]*Fact
	// index are the files' indexes, by snapshot.
	index map[psi.SnapshotID]int

	// symKeys are when each symbol was interned, by ID-1, while keyed
	// (see numberSymbols): in pass symPhase of file symFile.
	symKeys  []symOrder
	symSeq   uint32
	symPhase uint8
	symFile  int32
	keyed    bool
	// errFiles are the files with errors, and unresolvedAt where in them
	// the checker reported a name it couldn't resolve (setErrors).
	errFiles     map[psi.SnapshotID]bool
	unresolvedAt map[psi.SnapshotID]map[syntax.Pos]bool

	// broken, if it isn't nil, says whose facts the Result leaves out:
	// the files an incremental update keeps the facts of, or those
	// analysis/ka has no facts of (facts.Build's skip).
	broken []bool
	// keptClasses, if it isn't nil, says which broken files' classes the
	// symbols needn't have: those whose symbols an incremental update
	// keeps from the last one (see Library.incremental).
	keptClasses []bool

	// probe is the completion's, if one is asked for.
	probe *check.Probe

	// negatedAt are the PREFIX_EXPRESSIONs of literals folded from them:
	// -1 is the literal's statement.
	negatedAt map[*syntax.IntLit]ElementID

	// receivers are the declarations of receivers: lambdas' and
	// extension functions'.
	receivers map[*types.VarSym]ElementID
	// varDecls are the declarations of variables the checker declares
	// without a declaration node of their own: a for loop's variable
	// and a catch clause's parameter, at their VALUE_PARAMETERs.
	varDecls map[*types.VarSym]ElementID
	// getterProps are the properties of the sources' getters.
	getterProps map[*syntax.FunDecl]*types.VarSym
	// libProps are the extension properties of the class path, by
	// their getters: see libExtProp.
	libProps map[*types.FunSym]*types.VarSym
	// builtinProps are the properties of built-in members: see builtinProp.
	builtinProps map[types.Builtin]*types.VarSym
	// classAt are the classes and objects the program declares, by
	// their declarations' elements.
	classAt map[ElementID]*types.ClassSym
	// later are visits that need every node's facts: return and receiver
	// targets.
	later []func()
}

func newBuilder(res *Result, snaps []*psi.Snapshot, files []*syntax.File, provs []*lower.Provenance, rec *recorder) *builder {
	b := &builder{res: res, snaps: snaps, files: files, provs: provs, rec: rec, facts: map[ElementID]*Fact{}, pending: map[psi.SnapshotID]map[ElementID]*Fact{},
		where: map[any]ElementID{}, names: map[*types.FunSym]string{}, symIDs: map[any]uint32{}, receivers: map[*types.VarSym]ElementID{}, varDecls: map[*types.VarSym]ElementID{}, getterProps: map[*syntax.FunDecl]*types.VarSym{}, libProps: map[*types.FunSym]*types.VarSym{}, builtinProps: map[types.Builtin]*types.VarSym{}, classAt: map[ElementID]*types.ClassSym{}, negatedAt: map[*syntax.IntLit]ElementID{}, pkgAnnots: map[string][]string{}}
	b.cv = converter{decl: b.decl, supers: map[*types.ClassSym][]string{}, types: newTypeTable()}
	b.snapAt = make(map[psi.SnapshotID]*psi.Snapshot, len(snaps))
	for _, s := range snaps {
		b.snapAt[s.ID()] = s
	}
	return b
}

type entry struct {
	n    any
	id   psi.NodeID
	rank int
}

// rank orders the AST nodes lowered from one psi node: the first visited
// wins where they disagree. A delegated property's generated accessors
// come from its PROPERTY too.
func rank(n any) int {
	switch n.(type) {
	case *syntax.PropDecl, *syntax.CtorParam, *syntax.ClassDecl, lower.WhenSubject:
		return 0
	case *syntax.FunDecl, *syntax.Param:
		return 1
	case *syntax.Call:
		return 2
	case *syntax.Member, *syntax.Ident:
		return 3
	}
	return 4
}

// build builds the facts one file at a time, and stores each file's
// before it builds the next one's, so that only one file's facts are
// whole Facts at once: the visits and the passes after them only set
// the facts of the file they visit, and the Result names symbols by
// numbers the files share, which build gives them at the end (see
// numberSymbols).
func (b *builder) build() {
	b.index = make(map[psi.SnapshotID]int, len(b.snaps))
	for i, s := range b.snaps {
		b.index[s.ID()] = i
	}
	var classes []*types.ClassSym // the classes of the files left out
	for i, p := range b.provs {
		sid := b.snaps[i].ID()
		if b.isBroken(i) {
			// Only where its declarations are, which the facts name, and
			// its classes, which the symbols have as the others' do, if
			// they don't have them already.
			withClasses := b.keptClasses == nil || !b.keptClasses[i]
			var cs []entry
			p.Each(func(n any, id psi.NodeID) {
				b.where[n] = ElementID{sid, id}
				if d, ok := n.(*syntax.ClassDecl); ok && d.Sym != nil && withClasses {
					cs = append(cs, entry{d.Sym, id, 0})
				}
			})
			// In node order, so that they are numbered the same every
			// build.
			slices.SortFunc(cs, func(a, c entry) int { return cmp.Compare(a.id, c.id) })
			for _, e := range cs {
				classes = append(classes, e.n.(*types.ClassSym))
			}
			continue
		}
		// Where the AST nodes are, which the visits of every file look
		// up: the entries of each file are found as it is built.
		p.Each(func(n any, id psi.NodeID) { b.where[n] = ElementID{sid, id} })
	}
	// The properties of source getters, for a read of an extension
	// property, which the checker sees as a call of its getter.
	var props func([]syntax.Decl)
	props = func(ds []syntax.Decl) {
		for _, d := range ds {
			switch d := d.(type) {
			case *syntax.PropDecl:
				if d.Getter != nil && d.Sym != nil {
					b.getterProps[d.Getter] = d.Sym
				}
			case *syntax.ClassDecl:
				props(d.Members)
			}
		}
	}
	for _, f := range b.files {
		props(f.Decls)
	}
	reported := b.reportsByFile()

	st := newStore(b.cv.types)
	files := make([]fileFacts, len(b.snaps))
	b.keyed = true
	var entries []entry
	for i, p := range b.provs {
		if b.isBroken(i) {
			continue
		}
		entries = entries[:0]
		p.Each(func(n any, id psi.NodeID) {
			entries = append(entries, entry{n, id, rank(n)})
		})
		slices.SortFunc(entries, func(a, c entry) int {
			if r := cmp.Compare(a.id, c.id); r != 0 {
				return r
			}
			return cmp.Compare(a.rank, c.rank)
		})
		files[i] = b.buildFile(i, entries, &reported[i], st)
		clear(entries)
	}
	b.numberSymbols(files)

	for _, c := range classes {
		b.sym(c)
	}
	if b.probe != nil {
		b.res.completion = b.completion(b.probe)
	}
	b.symbols()
	b.res.setFiles(b.snaps, files)
}

// fileReports are what the checker reported of a file's nodes.
type fileReports struct {
	imports []*syntax.Import
	stmts   []syntax.Stmt
	dead    []any
}

// reportsByFile returns what the checker reported, by file, of the
// files whose facts the Result has: member imports in node order.
func (b *builder) reportsByFile() []fileReports {
	out := make([]fileReports, len(b.snaps))
	file := func(n any) *fileReports {
		if el, ok := b.where[n]; ok {
			if i, ok := b.index[el.Snapshot]; ok && !b.isBroken(i) {
				return &out[i]
			}
		}
		return nil
	}
	for imp := range b.rec.memberImports {
		if r := file(imp); r != nil {
			r.imports = append(r.imports, imp)
		}
	}
	for i := range out {
		slices.SortFunc(out[i].imports, func(a, c *syntax.Import) int { return cmp.Compare(b.where[a].Node, b.where[c].Node) })
	}
	for s := range b.rec.stmt {
		var n any = s
		if es, ok := s.(*syntax.ExprStmt); ok {
			n = es.X
		}
		if r := file(n); r != nil {
			r.stmts = append(r.stmts, s)
		}
	}
	for n := range b.rec.dead {
		m := n
		if es, ok := n.(*syntax.ExprStmt); ok {
			m = es.X
		}
		if r := file(m); r != nil {
			r.dead = append(r.dead, n)
		}
	}
	return out
}

// buildFile builds the facts of the ith file, whose AST nodes entries
// are, in node order, and returns them stored in st.
func (b *builder) buildFile(i int, entries []entry, rep *fileReports, st *store) fileFacts {
	sid := b.snaps[i].ID()
	b.cur, b.symFile = sid, int32(i)
	if p := b.pending[sid]; p != nil {
		maps.Copy(b.facts, p)
		delete(b.pending, sid)
	}
	b.symPhase = 0
	for _, e := range entries {
		b.visit(e.n, ElementID{sid, e.id})
	}
	// The other type references the checker resolved, after the
	// declarations' own, which win: type arguments, function types'
	// parts, typealiases, casts and bounds.
	for _, e := range entries {
		if r, ok := e.n.(*syntax.TypeRef); ok {
			if t, ok := b.rec.typeRefs[r]; ok {
				b.typeRef(r, t)
			}
		}
	}
	b.symPhase = 1
	b.memberImports(rep.imports)
	b.symPhase = 2
	for _, f := range b.later {
		f()
	}
	clear(b.later)
	b.later = b.later[:0]
	b.packages(entries)
	b.negated(i)
	b.usedAsExpression(rep.stmts)
	b.wrappers(i)
	b.unreachable(rep.dead)
	b.annotations(i)
	b.unresolved(sid)

	// The facts in node order, stored.
	fs := make([]*Fact, 0, len(b.facts))
	for _, f := range b.facts {
		fs = append(fs, f)
	}
	slices.SortFunc(fs, func(a, c *Fact) int { return cmp.Compare(a.Element.Node, c.Element.Node) })
	ff := st.freezeFile(sid, fs)
	clear(b.facts)
	b.slab.reset()
	b.cur = 0
	return ff
}

// A symOrder is when the builder interned a symbol, as it would have had
// it visited every file before the passes after the visits: the pass,
// the file, and the order of the call among the builder's.
type symOrder struct {
	phase uint8
	file  int32
	seq   uint32
}

func (k symOrder) compare(o symOrder) int {
	return cmp.Or(cmp.Compare(k.phase, o.phase), cmp.Compare(k.file, o.file), cmp.Compare(k.seq, o.seq))
}

// numberSymbols numbers the symbols the files' facts name in the order
// of their keys, the order the builder would have interned them in had
// it visited every file before the passes after the visits, as it did
// before it built a file at a time, and renumbers the facts of files
// to match.
func (b *builder) numberSymbols(files []fileFacts) {
	b.keyed = false
	keys := b.symKeys
	b.symKeys = nil
	order := make([]uint32, len(keys)) // the IDs, by their numbers
	for i := range order {
		order[i] = uint32(i + 1)
	}
	slices.SortFunc(order, func(x, y uint32) int { return keys[x-1].compare(keys[y-1]) })
	ids := make([]uint32, len(keys)) // the numbers, by ID
	same := true
	for n, id := range order {
		ids[id-1] = uint32(n + 1)
		same = same && id == uint32(n+1)
	}
	if same {
		return
	}
	syms := make([]any, len(b.syms))
	for n, id := range order {
		syms[n] = b.syms[id-1]
		b.symIDs[syms[n]] = uint32(n + 1)
	}
	b.syms = syms
	renumber := func(id uint32) uint32 {
		if id != 0 {
			return ids[id-1]
		}
		return 0
	}
	for i := range files {
		files[i].renumber(renumber)
	}
}

// A factSlab allocates the facts of the file the builder builds, which
// it stores before it builds the next one's, in chunks it reuses.
type factSlab struct {
	chunks [][]Fact
	n      int // the facts allocated
}

const slabChunk = 1024

// new returns a zero fact.
func (s *factSlab) new() *Fact {
	c, k := s.n/slabChunk, s.n%slabChunk
	if c == len(s.chunks) {
		s.chunks = append(s.chunks, make([]Fact, slabChunk))
	}
	s.n++
	return &s.chunks[c][k]
}

// reset frees the facts allocated, zeroing them so that what they
// point to may be collected.
func (s *factSlab) reset() {
	for c := 0; c*slabChunk < s.n; c++ {
		clear(s.chunks[c][:min(slabChunk, s.n-c*slabChunk)])
	}
	s.n = 0
}

// isBroken reports whether the Result leaves out the ith file's facts.
func (b *builder) isBroken(i int) bool { return b.broken != nil && b.broken[i] }

// fact returns the fact of el, adding it.
func (b *builder) fact(el ElementID) *Fact {
	if el.Snapshot != b.cur {
		return b.otherFact(el)
	}
	f := b.facts[el]
	if f == nil {
		f = b.slab.new()
		f.Element = el
		b.facts[el] = f
	}
	return f
}

// otherFact returns the fact of el, of a file other than the one built.
func (b *builder) otherFact(el ElementID) *Fact {
	i, ok := b.index[el.Snapshot]
	if !ok || b.isBroken(i) {
		return &Fact{Element: el} // which the Result leaves out
	}
	if int32(i) < b.symFile || b.symPhase > 0 {
		panic(fmt.Sprintf("analysis: a fact of %s set building %s", b.snaps[i].Path(), b.snaps[b.symFile].Path()))
	}
	// A later file's, which its visits merge into.
	m := b.pending[el.Snapshot]
	if m == nil {
		m = map[ElementID]*Fact{}
		b.pending[el.Snapshot] = m
	}
	f := m[el]
	if f == nil {
		f = &Fact{Element: el}
		m[el] = f
	}
	return f
}

// decl returns the psi node of AST node d, or nil.
func (b *builder) decl(d any) *ElementID {
	if d == nil {
		return nil
	}
	if el, ok := b.where[d]; ok {
		return &el
	}
	return nil
}

func (b *builder) node(el ElementID) psi.NodeRef {
	if s := b.snapAt[el.Snapshot]; s != nil {
		return s.Node(el.Node)
	}
	return psi.NodeRef{}
}

// sym returns the ID of symbol s, interning it; 0 for nil.
func (b *builder) sym(s any) uint32 {
	switch s := s.(type) {
	case *types.VarSym:
		if s == nil {
			return 0
		}
	case *types.FunSym:
		if s == nil {
			return 0
		}
	case *types.ClassSym:
		if s == nil {
			return 0
		}
	default:
		return 0
	}
	var k symOrder
	if b.keyed {
		b.symSeq++
		k = symOrder{b.symPhase, b.symFile, b.symSeq}
	}
	if id, ok := b.symIDs[s]; ok {
		if b.keyed && k.compare(b.symKeys[id-1]) < 0 {
			b.symKeys[id-1] = k
		}
		return id
	}
	b.syms = append(b.syms, s)
	id := uint32(len(b.syms))
	b.symIDs[s] = id
	if b.keyed {
		b.symKeys = append(b.symKeys, k)
	}
	return id
}

// getterSym is the symbol of a read through getter g: the property, if
// g is a source property's getter, as kotlinc's for an extension
// property's read, which the checker sees as g's call.
func (b *builder) getterSym(g *types.FunSym) uint32 {
	switch d := g.Decl.(type) {
	case *syntax.FunDecl:
		if v := b.getterProps[d]; v != nil {
			return b.sym(v)
		}
	case *syntax.PropDecl:
		if d.Sym != nil {
			return b.sym(d.Sym)
		}
	}
	return b.sym(g)
}

// libExtProp returns the extension property of the class path that a
// read of name through getter g reads, or nil: the checker knows only its
// getter, but the property is what kotlinc resolves the name to, and
// what an import of it names, kotlin.time.Duration.Companion.nanoseconds.
// With anyKotlin, it returns any property Kotlin compiled whose getter g
// is, an object's or a companion's member or a top-level one: what a
// bare name, imported or not, reads.
func (b *builder) libExtProp(g *types.FunSym, name string, anyKotlin bool) *types.VarSym {
	if g == nil || g.Decl != nil || name == "" {
		return nil
	}
	if !g.Ext && !(anyKotlin && kotlinGetter(g)) {
		return nil
	}
	if v := b.libProps[g]; v != nil {
		return v
	}
	v := &types.VarSym{Name: name, Type: g.Ret, Kind: types.Global, Facade: g.Facade, Pkg: g.Pkg, Deprecated: g.Deprecated}
	if g.Owner != nil {
		v.Kind, v.Owner = types.Prop, g.Owner
	}
	b.libProps[g] = v
	return v
}

// kotlinGetter reports whether g, a getter of the class path, is a
// Kotlin property's: a top-level one's, or a member of a class Kotlin
// compiled. A Java class's getP is a method that Kotlin reads as a
// synthetic property p, which isn't declared, nor imported.
func kotlinGetter(g *types.FunSym) bool {
	if g.Owner == nil {
		return g.Facade != ""
	}
	return g.Owner.FromKotlin
}

// libExtPropRead sets the facts of a read of name through getter g, if
// it is one of an extension property of the class path (with anyKotlin,
// of any property Kotlin compiled; see libExtProp): the property, with
// the getter as its accessor.
func (b *builder) libExtPropRead(g *types.FunSym, name string, anyKotlin bool, f *Fact) bool {
	v := b.libExtProp(g, name, anyKotlin)
	if v == nil {
		return false
	}
	f.Symbol = b.sym(v)
	f.ImportableName = varFQ(v)
	f.Accessors = []Call{b.funCall(g)}
	return true
}

// merge sets the fields of f that are unset to src's.
func merge(f *Fact, src Fact) {
	if f.Role == "" {
		f.Role = src.Role
	}
	if f.Type == nil {
		f.Type = src.Type
	}
	if f.Symbol == 0 {
		f.Symbol = src.Symbol
	}
	if f.Call == nil {
		f.Call = src.Call
	}
	if f.Builtin == "" {
		f.Builtin = src.Builtin
	}
	f.Classifier = f.Classifier || src.Classifier
	if f.ImportableName == "" {
		f.ImportableName = src.ImportableName
	}
	if f.Package == "" {
		f.Package = src.Package
	}
	if f.When == nil {
		f.When = src.When
	}
	if !f.FlowNonNull && !f.DefinitelyNonNull {
		f.FlowNonNull, f.DefinitelyNonNull = src.FlowNonNull, src.DefinitelyNonNull
	}
	f.UsedAsExpression = f.UsedAsExpression || src.UsedAsExpression
	f.ImpossibleCast = f.ImpossibleCast || src.ImpossibleCast
	f.Unreachable = f.Unreachable || src.Unreachable
	f.SuspendOperation = f.SuspendOperation || src.SuspendOperation
	if f.LambdaParameters == nil {
		f.LambdaParameters, f.ImplicitParameter = src.LambdaParameters, src.ImplicitParameter
	}
	if f.LambdaReceiver == nil {
		f.LambdaReceiver = src.LambdaReceiver
	}
	if f.ReturnTarget == nil {
		f.ReturnTarget = src.ReturnTarget
	}
	if f.ImplicitReceiver == nil {
		f.ImplicitReceiver = src.ImplicitReceiver
	}
	if f.Accessors == nil {
		f.Accessors = src.Accessors
	}
	if f.ReceiverTarget == nil {
		f.ReceiverTarget = src.ReceiverTarget
	}
	if f.DelegateType == nil {
		f.DelegateType = src.DelegateType
	}
	if f.DelegatedCalls == nil {
		f.DelegatedCalls = src.DelegatedCalls
	}
	if f.OperatorCalls == nil {
		f.OperatorCalls = src.OperatorCalls
	}
	if f.NonNullLeftSubtypeRight == nil {
		f.NonNullLeftSubtypeRight = src.NonNullLeftSubtypeRight
	}
	if f.Deprecated == nil {
		f.Deprecated = src.Deprecated
	}
}

func (b *builder) set(el ElementID, src Fact) {
	merge(b.fact(el), src)
}

// typeRef sets the type of a declaration's type reference.
func (b *builder) typeRef(r *syntax.TypeRef, t types.Type) {
	if r == nil {
		return
	}
	el, ok := b.where[r]
	if !ok {
		return
	}
	ct := b.cv.typ(t)
	if ct == nil {
		return
	}
	f := Fact{Role: "type", Type: ct}
	if a := b.rec.aliases[r]; a != nil {
		f.ImportableName = aliasFQ(a)
	}
	if t.K == types.Class && b.node(el).Kind() == "USER_TYPE" {
		f.Deprecated = deprecated(classDeprecation(t.C))
	}
	b.set(el, f)
	// The type is recorded on the USER_TYPE; the TYPE_REFERENCE around it,
	// through a NULLABLE_TYPE, is the same type.
	for n := b.node(el).Parent(); n.Valid(); n = n.Parent() {
		k := n.Kind()
		if k != "NULLABLE_TYPE" && k != "TYPE_REFERENCE" {
			break
		}
		if k == "TYPE_REFERENCE" {
			b.set(ElementID{Snapshot: el.Snapshot, Node: n.ID()}, Fact{Role: "type", Type: ct, ImportableName: f.ImportableName})
			break
		}
	}
}

func (b *builder) visit(n any, el ElementID) {
	switch x := n.(type) {
	case *syntax.PropDecl:
		b.propDecl(x, el)
	case lower.WhenSubject:
		// when (val x = e): x, a local the checker declares.
		if s := x.When.SubjSym; s != nil && x.When.SubjVar != "" {
			b.declares(s, el)
			b.set(el, Fact{Role: "declaration", Symbol: b.sym(s)})
			b.typeRef(x.When.SubjType, s.Type)
		}
	case *syntax.FunDecl:
		if x.Sym == nil {
			return
		}
		b.set(el, Fact{Role: "declaration", Symbol: b.sym(x.Sym)})
		b.typeRef(x.Ret, x.Sym.Ret)
		if x.Recv != nil {
			b.typeRef(x.Recv, x.Sym.Recv)
		}
		if x.RecvSym != nil {
			b.receivers[x.RecvSym] = el
		}
	case *syntax.ClassDecl:
		if x.Sym != nil {
			b.set(el, Fact{Role: "declaration", Symbol: b.sym(x.Sym)})
			b.classAt[el] = x.Sym
		}
	case *syntax.CtorParam:
		s := x.Sym
		if x.IsProp && x.PropSym != nil {
			s = x.PropSym
		}
		if s != nil {
			b.set(el, Fact{Role: "declaration", Symbol: b.sym(s)})
			if !x.Param.Vararg {
				b.typeRef(x.Type, s.Type)
			}
		}
	case *syntax.Param:
		if x.Sym != nil {
			b.set(el, Fact{Role: "declaration", Symbol: b.sym(x.Sym)})
			if !x.Vararg {
				b.typeRef(x.Type, x.Sym.Type)
			}
		}
	case *syntax.LambdaParam:
		if x.Sym != nil {
			b.set(el, Fact{Role: "declaration", Symbol: b.sym(x.Sym)})
			b.typeRef(x.Type, x.Sym.Type)
		}
	case *syntax.Catch:
		if x.Sym != nil {
			b.typeRef(x.Type, x.Sym.Type)
			b.varDecl(x.Sym, b.node(el).ChildKind(psi.KindVALUE_PARAMETER_LIST).ChildKind(psi.KindVALUE_PARAMETER), el.Snapshot)
		}
	case *syntax.VarStmt:
		b.varStmt(x, el)
	case *syntax.SuperType:
		b.typeRef(x.Type, x.T)
	case *syntax.Assign:
		// A compound assignment's operator call: x.plusAssign(v), or
		// the x.plus(v) of x = x.plus(v).
		b.set(el, Fact{Role: "statement", Call: b.call(operatorCall(x.Stmts))})
	case *syntax.Destructure:
		b.destructured(x, b.node(el), el.Snapshot)
	case *syntax.For:
		if x.Sym != nil && x.Names == nil {
			b.varDecl(x.Sym, b.node(el).ChildKind(psi.KindVALUE_PARAMETER), el.Snapshot)
		}
		if x.Names != nil && x.Body != nil {
			d := b.node(el).ChildKind(psi.KindVALUE_PARAMETER).ChildKind(psi.KindDESTRUCTURING_DECLARATION)
			b.destructured(generatedDestructure(x.Body, x.Var), d, el.Snapshot)
		}
		// A loop over a collection calls its iterator's operators.
		lf := Fact{Role: "statement"}
		for _, f := range []*types.FunSym{x.Iter, x.HasNext, x.Next} {
			if f != nil {
				lf.OperatorCalls = append(lf.OperatorCalls, b.funCall(f))
				lf.SuspendOperation = lf.SuspendOperation || f.Suspend
			}
		}
		if lf.OperatorCalls != nil {
			b.set(el, lf)
		}
	case syntax.Expr:
		b.expr(x, el)
	}
}

// declares records el as the declaration of v if v has no declaration
// node of its own, as a when subject's variable and a destructuring
// declaration's entries, which the checker declares in generated
// statements, don't.
func (b *builder) declares(v *types.VarSym, el ElementID) {
	if _, ok := b.varDecls[v]; !ok && b.decl(v.Decl) == nil {
		b.varDecls[v] = el
	}
}

// varDecl sets the declaration fact of d, a VALUE_PARAMETER that declares
// v, and records d as v's declaration if v has no declaration node of its
// own.
func (b *builder) varDecl(v *types.VarSym, d psi.NodeRef, snap psi.SnapshotID) {
	if !d.Valid() {
		return
	}
	el := ElementID{snap, d.ID()}
	if b.decl(v.Decl) == nil {
		b.varDecls[v] = el
	}
	b.set(el, Fact{Role: "declaration", Symbol: b.sym(v)})
}

func (b *builder) propDecl(x *syntax.PropDecl, el ElementID) {
	if x.DelegateOf != nil {
		// The x$delegate field, from PROPERTY_DELEGATE: the delegate's
		// value, typed as the field.
		if x.Sym != nil {
			b.set(el, Fact{Role: "expression", Type: b.cv.typ(x.Sym.Type)})
		}
		return
	}
	if x.Sym == nil {
		return
	}
	f := Fact{Role: "declaration", Symbol: b.sym(x.Sym)}
	if x.Field != nil && x.Field.DelegateOf == x && x.Field.Sym != nil {
		f.DelegateType = b.cv.typ(x.Field.Sym.Type)
		var calls []*syntax.Call
		for _, acc := range []*syntax.FunDecl{x.Getter, x.Setter} {
			if acc == nil {
				continue
			}
			visit := func(n any) bool {
				if c, ok := n.(*syntax.Call); ok && c.Sym != nil && (c.Sym.Name == "getValue" || c.Sym.Name == "setValue") {
					if cl := b.call(c); cl != nil {
						if t, ok := lazyResult(x.Field.Init); ok && c.Sym.Name == "getValue" {
							cl.ReturnType = b.cv.typ(t)
						}
						f.DelegatedCalls = append(f.DelegatedCalls, *cl)
					}
					calls = append(calls, c)
					return false
				}
				return true
			}
			// Inspect doesn't enter declarations: walk the body.
			if acc.Body != nil {
				syntax.Inspect(acc.Body, visit)
			}
			if acc.ExprBody != nil {
				syntax.Inspect(acc.ExprBody, visit)
			}
		}
		b.delegateDeprecation(el, calls)
	}
	b.set(el, f)
	b.typeRef(x.Type, x.Sym.Type)
	if x.Recv != nil && x.Getter != nil && x.Getter.Sym != nil {
		b.typeRef(x.Recv, x.Getter.Sym.Recv)
	}
}

// delegateDeprecation gives the delegate of property el, its
// PROPERTY_DELEGATE node, the deprecation of the first of the getValue and
// setValue calls that is deprecated: kotlinc reports a deprecated delegate
// operator on the delegate.
func (b *builder) delegateDeprecation(el ElementID, calls []*syntax.Call) {
	for _, c := range calls {
		if c == nil || c.Sym == nil {
			continue
		}
		if d := deprecated(symDeprecation(c.Sym)); d != nil {
			if ref := b.node(el).ChildKind(psi.KindPROPERTY_DELEGATE); ref.Valid() {
				b.set(ElementID{el.Snapshot, ref.ID()}, Fact{Deprecated: d})
			}
			return
		}
	}
}

// lazyResult returns the result type of the lambda of delegate x, a call
// of the standard library's lazy without type arguments, which kotlinc
// infers lazy's T from, the property's type being only its upper bound:
// val a: Int? by lazy { 5 } reads a Lazy<Int>.
func lazyResult(x syntax.Expr) (types.Type, bool) {
	c, ok := x.(*syntax.Call)
	if !ok || c.Sym == nil || c.Sym.Decl != nil || c.Sym.Name != "lazy" || len(c.TypeArgs) > 0 || len(c.Args) == 0 {
		return types.Type{}, false
	}
	l, ok := c.Args[len(c.Args)-1].(*syntax.Lambda)
	if !ok || l.Ref != nil || l.Body == nil || len(l.Body.Stmts) == 0 {
		return types.Type{}, false
	}
	e, ok := l.Body.Stmts[len(l.Body.Stmts)-1].(*syntax.ExprStmt)
	if !ok || e.X.Type().K == types.Invalid {
		return types.Type{}, false
	}
	return e.X.Type(), true
}

func (b *builder) varStmt(x *syntax.VarStmt, el ElementID) {
	if x.Sym == nil {
		return
	}
	b.declares(x.Sym, el)
	f := Fact{Role: "declaration", Symbol: b.sym(x.Sym)}
	if x.DelegateSym != nil {
		f.DelegateType = b.cv.typ(x.DelegateSym.Type)
		for _, c := range []*syntax.Call{x.Get, x.Set} {
			if c != nil {
				if cl := b.call(c); cl != nil {
					f.DelegatedCalls = append(f.DelegatedCalls, *cl)
				}
			}
		}
		b.delegateDeprecation(el, []*syntax.Call{x.Get, x.Set})
	}
	b.set(el, f)
	b.typeRef(x.Type, x.Sym.Type)
}

// destructured gives each entry of DESTRUCTURING_DECLARATION d the
// declaration fact of the local that s, which the checker expanded,
// declares for it, and the property a name-based entry renames, (val a =
// p), the reference fact of its read. s's first statement holds the
// destructured value; the others declare the entries in order, but for
// _ unless it renames a property.
func (b *builder) destructured(s *syntax.Destructure, d psi.NodeRef, snap psi.SnapshotID) {
	if s == nil || !d.Valid() || len(s.Stmts) == 0 {
		return
	}
	vars := s.Stmts[1:]
	for e := d.FirstChild(); e.Valid() && len(vars) > 0; e = e.NextSibling() {
		if e.NumericKind() != psi.KindDESTRUCTURING_DECLARATION_ENTRY {
			continue
		}
		ref := e.ChildKind(psi.KindREFERENCE_EXPRESSION)
		if e.Name() == "_" && !(ref.Valid() && s.Form.NameBased()) {
			continue
		}
		if vars[0].Name == e.Name() {
			b.varStmt(vars[0], ElementID{Snapshot: snap, Node: e.ID()})
			if m, ok := vars[0].Init.(*syntax.Member); ok && ref.Valid() && s.Form.NameBased() {
				f := Fact{Type: b.cv.typ(m.Type())}
				b.member(m, &f)
				b.set(ElementID{Snapshot: snap, Node: ref.ID()}, f)
			}
		}
		vars = vars[1:]
	}
}

// generatedDestructure returns the declaration the checker put at the
// start of body for a lambda parameter's or a for loop's destructuring,
// which reads the variable named tmp.
func generatedDestructure(body *syntax.Block, tmp string) *syntax.Destructure {
	for _, st := range body.Stmts {
		if d, ok := st.(*syntax.Destructure); ok {
			if id, ok := d.Init.(*syntax.Ident); ok && id.Name == tmp {
				return d
			}
		}
	}
	return nil
}

// expr visits an expression.
func (b *builder) expr(x syntax.Expr, el ElementID) {
	f := Fact{Role: "expression", Type: b.cv.typ(x.Type())}
	if t, ok := b.rec.stmtTypes[x]; ok && f.Type == nil {
		f.Type = b.cv.typ(t)
	}
	switch x := x.(type) {
	case *syntax.Ident:
		b.ident(x, el, &f)
	case *syntax.Member:
		b.member(x, &f)
	case *syntax.Call:
		b.callExpr(x, el, &f)
	case *syntax.Index:
		f.Call = b.call(x.Call)
	case *syntax.Binary:
		f.Call = b.call(x.Call)
		if f.Call == nil && (x.Op == syntax.EQ || x.Op == syntax.NE) {
			f.Call = b.equalsCall(x.X.Type())
		}
		if f.Call == nil {
			f.Call = b.builtinBinary(x.Op, x.X.Type(), x.Y.Type(), x.Type())
		}
		if sub, ok := b.rec.elvis[x]; ok {
			f.NonNullLeftSubtypeRight = &sub
			// x ?: y never evaluates y if x can't be null: kotlinc
			// reports the elvis as unreachable code.
			if t := x.X.Type(); !t.P && t.K != types.Invalid && !types.MayBeNull(t) {
				f.Unreachable = true
			}
		}
	case *syntax.Unary:
		f.Call = b.call(x.Call)
		if f.Call == nil && x.Stmts != nil {
			// x++ on other types: the x.inc() of x = x.inc().
			f.Call = b.call(operatorCall(x.Stmts))
		}
		if f.Call == nil {
			f.Call = b.builtinUnary(x.Op, x.X.Type(), x.Type())
		}
	case *syntax.Lambda:
		for _, p := range x.Params {
			if p.Sym != nil {
				f.LambdaParameters = append(f.LambdaParameters, b.sym(p.Sym))
			}
			if pel, ok := b.where[p]; ok && p.Names != nil && x.Body != nil {
				b.destructured(generatedDestructure(x.Body, p.Name), b.node(pel).ChildKind(psi.KindDESTRUCTURING_DECLARATION), pel.Snapshot)
			}
		}
		if x.It != nil && len(x.Params) == 0 {
			f.LambdaParameters = []uint32{b.sym(x.It)}
			f.ImplicitParameter = true
		}
		if f.LambdaParameters == nil {
			f.LambdaParameters = []uint32{}
		}
		if x.Recv != nil {
			b.receivers[x.Recv] = el
			f.LambdaReceiver = b.cv.typ(x.Recv.Type)
		}
		switch {
		case x.Ref != nil:
			// A callable reference: the call its body makes, or the
			// property it reads.
			if c := refCall(x); c != nil {
				f.Call = b.call(c)
			} else {
				f.Symbol = b.refProp(x)
			}
		case x.SuspendMod:
			b.suspendCall(x, el)
		}
	case *syntax.When:
		f.When = b.when(x)
	case *syntax.Is:
		b.typeRef(x.Ref, x.Target)
	case *syntax.As:
		b.typeRef(x.Ref, x.Target)
		f.ImpossibleCast = !b.castPossible(x.X.Type(), x.Target)
	case *syntax.Jump:
		if x.Kind == syntax.RETURN {
			b.later = append(b.later, func() { b.returnTarget(x, el) })
		}
	case *syntax.This:
		b.later = append(b.later, func() { b.receiverTarget(x, el) })
	case *syntax.ObjectExpr:
		if x.Decl != nil && x.Decl.Sym != nil {
			f.Symbol = b.sym(x.Decl.Sym)
		}
	}
	if f.Type == nil && f.Symbol != 0 && b.errFiles[el.Snapshot] && x.Type().K == types.Invalid {
		switch x.(type) {
		case *syntax.Ident, *syntax.Member:
			// A variable of a type kc couldn't resolve.
			f.Type = &errorType
		}
	}
	if m := safeAccess(x); m != nil && m.SelNonNull {
		// x?.a on an x that can't be null: as kotlinc's binding
		// context, the type stays a?'s, which the compiler's own
		// UNNECESSARY_SAFE_CALL reads, and data flow knows it non-null.
		if rt := m.X.Type(); rt.K != types.Invalid && !rt.P && !types.MayBeNull(rt) {
			f.FlowNonNull, f.DefinitelyNonNull = true, true
		}
	}
	b.set(el, f)
}

// safeAccess returns the safe access x is, x?.a or x?.f(), or nil.
func safeAccess(x syntax.Expr) *syntax.Member {
	switch x := x.(type) {
	case *syntax.Member:
		if x.Safe {
			return x
		}
	case *syntax.Call:
		if m, ok := x.Fun.(*syntax.Member); ok && m.Safe && !x.Invoke {
			return m
		}
	}
	return nil
}

// ident visits a simple name.
func (b *builder) ident(x *syntax.Ident, el ElementID, f *Fact) {
	f.Role = "reference"
	switch {
	case x.Member != nil:
		b.member(x.Member, f)
		f.Role = "reference"
		f.ImplicitReceiver = b.implicitReceiver(x.Member, nil, el)
		return
	case x.Sym != nil:
		if x.Sym.Kind == types.Prop {
			f.ImplicitReceiver = b.implicitReceiver(x, x.Sym.Owner, el)
		}
		f.Symbol = b.sym(x.Sym)
		f.Deprecated = deprecated(symDeprecation(x.Sym))
		if x.Sym.Kind == types.Global {
			f.ImportableName = varFQ(x.Sym)
		}
		b.flow(x.Sym, x.Type(), f)
	case x.Getter != nil:
		f.Symbol = b.getterSym(x.Getter)
		f.Deprecated = deprecated(symDeprecation(x.Getter))
		if !x.Getter.Static {
			f.ImplicitReceiver = b.implicitReceiver(x, x.Getter.Owner, el)
		}
		if x.Getter.Owner == nil {
			f.ImportableName = funFQ(x.Getter)
		}
		// A bare name reads the property, as kotlinc resolves it and as
		// an import of it, a.Ids.List, names it: not its getter.
		b.libExtPropRead(x.Getter, x.Name, true, f)
	case x.Object != nil:
		f.Symbol = b.sym(x.Object)
		f.Classifier = true
		f.ImportableName = classFQ(x.Object)
		f.Deprecated = deprecated(classDeprecation(x.Object))
	}
	if x.Call != nil {
		f.Call = b.call(x.Call)
	}
}

// accessors returns the getter and setter of the property a member
// access names, with the accessors they override as Targets.
func (b *builder) accessors(x *syntax.Member) []Call {
	switch {
	case x.Getter != nil && x.Getter.Owner != nil && !x.Entries:
		// A Java getter seen as a property, and its setter.
		g := b.funCall(x.Getter)
		g.Targets = b.targets(x.Getter)
		g.OwnerClassID = b.builtinOwner(g.OwnerClassID, x)
		out := []Call{g}
		set := x.Setter
		if set == nil {
			set = javaSetter(x.Getter)
		}
		if set != nil {
			s := b.funCall(set)
			s.Targets = b.targets(set)
			out = append(out, s)
		}
		return out
	case x.Prop != nil && (x.Prop.Kind == types.Prop || x.Prop.Kind == types.Global):
		get := func(p *types.VarSym) Call { return b.propAccessor(p, "get") }
		set := func(p *types.VarSym) Call { return b.propAccessor(p, "set") }
		var supers []*types.VarSym
		if p := x.Prop; p.Kind == types.Prop && p.Owner != nil {
			p.Owner.Supertypes(func(o *types.ClassSym) bool {
				if q := o.Prop(p.Name); o != p.Owner && q != nil {
					supers = append(supers, q)
				}
				return true
			})
		}
		out := []Call{get(x.Prop)}
		for _, q := range supers {
			out[0].Targets = append(out[0].Targets, get(q))
		}
		if x.Prop.Mutable {
			s := set(x.Prop)
			for _, q := range supers {
				if q.Mutable {
					s.Targets = append(s.Targets, set(q))
				}
			}
			out = append(out, s)
		}
		return out
	}
	return nil
}

// propAccessor describes a Kotlin property's getter or setter, kind get
// or set, as kotlinc names it: Owner.<get-p>.
func (b *builder) propAccessor(p *types.VarSym, kind string) Call {
	fq := varFQ(p)
	prefix := strings.TrimSuffix(fq, p.Name)
	c := Call{Name: prefix + "<" + kind + "-" + p.Name + ">", OwnerClassID: classID(p.Owner), Declaration: b.decl(p.Decl), StableNames: true}
	t := b.cv.typ(p.Type)
	if t == nil {
		t = &Type{}
	}
	if kind == "get" {
		c.DeclaredReturnType = t
	} else {
		c.Parameters, c.ParameterNames, c.Varargs = []Type{*t}, []string{"value"}, []bool{false}
		c.DeclaredReturnType = b.cv.typ(types.UnitType)
	}
	return c
}

// javaSetter returns the setter that goes with Java getter g, getP or
// isP: setP of one parameter of g's return type, in g's class or one of
// its supertypes.
func javaSetter(g *types.FunSym) *types.FunSym {
	var name string
	switch {
	case strings.HasPrefix(g.Name, "get"):
		name = "set" + g.Name[3:]
	case strings.HasPrefix(g.Name, "is"):
		name = "set" + g.Name[2:]
	default:
		return nil
	}
	var found *types.FunSym
	g.Owner.Supertypes(func(o *types.ClassSym) bool {
		for _, f := range o.Methods[name] {
			if len(f.Params) == 1 && !f.Static && f.Params[0].Type.NonNull() == g.Ret.NonNull() {
				found = f
				return false
			}
		}
		return true
	})
	return found
}

// member visits x.name.
func (b *builder) member(x *syntax.Member, f *Fact) {
	f.Role = "reference"
	switch {
	case x.Prop != nil:
		f.Symbol = b.sym(x.Prop)
		f.Deprecated = deprecated(symDeprecation(x.Prop))
		b.flow(x.Prop, x.Type(), f)
	case x.Field != nil:
		f.Symbol = b.sym(x.Field)
	case x.Getter != nil:
		f.Symbol = b.getterSym(x.Getter)
		f.Deprecated = deprecated(symDeprecation(x.Getter))
	case x.Object != nil:
		f.Symbol = b.sym(x.Object)
		f.Classifier = true
		f.ImportableName = classFQ(x.Object)
		f.Deprecated = deprecated(classDeprecation(x.Object))
	case x.Builtin == types.StrLength || x.Builtin == types.CharCode:
		f.Symbol = b.sym(b.builtinProp(x.Builtin))
	}
	lib := x.Prop == nil && x.Field == nil && b.libExtPropRead(x.Getter, x.Name, false, f)
	if !lib && x.Prop == nil && x.Field == nil {
		// a.p, or p of an object or companion an import names, reads
		// the property Kotlin compiled, as kotlinc resolves it: not its
		// getter. Its accessors stay the getter and setter.
		if v := b.libExtProp(x.Getter, x.Name, true); v != nil {
			f.Symbol = b.sym(v)
		}
	}
	if x.Static != nil && !x.EvalX {
		// X names the class: Math in Math.max.
		if el, ok := b.where[x.X]; ok {
			b.set(el, Fact{Role: "reference", Symbol: b.sym(x.Static), Classifier: true, ImportableName: classFQ(x.Static)})
		}
	}
	if x.Call != nil {
		f.Call = b.call(x.Call)
	}
	if !lib {
		f.Accessors = b.accessors(x)
	}
}

// builtinOwner is the class whose member a read of a mapped collection's
// property, mutableListOf<Int>().size, reads: the receiver's class,
// which declares every member it inherits (the built-ins have their
// fake overrides, and FIR gives a Java class's its own, overriding or
// inherited: SimpleEntry(k, v).key is java.util.AbstractMap.SimpleEntry's
// key), where kc's is the Java interface's, java.util.List, named as
// Kotlin's read-only kotlin.collections.List.
func (b *builder) builtinOwner(owner string, x *syntax.Member) string {
	if x.X == nil || x.Static != nil || !strings.HasPrefix(owner, "kotlin/collections/") {
		return owner
	}
	t := x.X.Type().NonNull()
	if t.K != types.Class || t.C == nil {
		return owner
	}
	rt := b.cv.typ(t)
	if rt == nil || rt.ClassID == "" || rt.ClassID == owner {
		return owner
	}
	return rt.ClassID
}

// builtinProp is the property of the standard library that a read of a
// built-in member reads, which the checker builds in: kotlin.String's
// length, a member, and Char.code, an extension property of package
// kotlin (CharCodeKt).
func (b *builder) builtinProp(bi types.Builtin) *types.VarSym {
	if v := b.builtinProps[bi]; v != nil {
		return v
	}
	var v *types.VarSym
	switch bi {
	case types.StrLength:
		// kotlin.String has no class of the class path: its own symbol, as
		// the built-ins declare it.
		str := &types.ClassSym{Name: "kotlin/String", KotlinName: "kotlin/String", External: true, FromKotlin: true}
		v = &types.VarSym{Name: "length", Type: types.IntType, Kind: types.Prop, Owner: str}
	case types.CharCode:
		v = &types.VarSym{Name: "code", Type: types.IntType, Kind: types.Global, Pkg: "kotlin", Facade: "kotlin/CharCodeKt"}
	default:
		return nil
	}
	b.builtinProps[bi] = v
	return v
}

// flow sets the facts of a read of v whose type t a smart cast may have
// made non-null: as kotlinc's binding context, the type is the declared
// one, with the cast a flag. A smart cast to another type keeps that
// type, as the Analysis API's expression type: a state: Any? that is
// Empty has type Empty.
func (b *builder) flow(v *types.VarSym, t types.Type, f *Fact) {
	d := v.Type
	if (d.N || d.P) && !t.N && !t.P && t.K != types.Invalid && t.K != types.Nothing {
		if dt := b.cv.typ(d); dt != nil && dropsNullOnly(d, t) {
			f.Type = dt
		}
		f.FlowNonNull, f.DefinitelyNonNull = true, true
	}
	if d.IsParam() && !d.N && !d.D && t.IsParam() && t.D {
		// A T whose bound is nullable that a smart cast makes T & Any.
		f.FlowNonNull, f.DefinitelyNonNull = true, true
	}
}

// dropsNullOnly reports whether t, a smart cast of a value of type d, is d
// made non-null: the same classifier and arguments (interned, so equal
// arguments are the same *Args), whatever its markers.
func dropsNullOnly(d, t types.Type) bool {
	n := d.NonNull()
	n.D, n.M, n.B = t.D, t.M, t.B
	return n == t
}

// substituted reports whether member f, called on a receiver of class
// cls, is a substitution override in cls, as FIR's member scope has it: cls
// inherits f from a supertype whose type arguments change a type of f's
// signature.
func substituted(cls *types.ClassSym, f *types.FunSym) bool {
	owner := f.Owner
	if cls == nil || owner == nil || cls == owner || len(owner.TypeParams) == 0 {
		return false
	}
	seen := map[*types.ClassSym]bool{cls: true}
	queue := []types.Type{cls.This()}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		t.C.Ensure()
		s := types.Subst{}
		for i, p := range t.C.TypeParams {
			if i < t.A.Len() {
				s[p] = t.A.Get(i)
			}
		}
		for _, st := range t.C.Supers {
			st = s.Apply(st)
			if st.K != types.Class || st.C == nil || seen[st.C] {
				continue
			}
			if st.C != owner {
				seen[st.C] = true
				queue = append(queue, st)
				continue
			}
			// The indexes of owner's type parameters the supertype's
			// arguments change: a member's types may name copies of
			// them, of the same owner and index.
			changed := map[int]bool{}
			for i := range owner.TypeParams {
				if i < st.A.Len() {
					a := st.A.Get(i)
					if a.V != types.Inv || a.T.K != types.TypeParam {
						changed[i] = true
					} else if p := a.T.Param(); p == nil || p.Owner != any(owner) || p.Index != i {
						changed[i] = true
					}
				}
			}
			uses := func(t types.Type) bool {
				return t.Has(func(u types.Type) bool {
					if u.K != types.TypeParam {
						return false
					}
					p := u.Param()
					return p != nil && p.Owner == any(owner) && changed[p.Index]
				})
			}
			if uses(f.Ret) || f.Recv.K != types.Invalid && uses(f.Recv) {
				return true
			}
			for _, p := range f.Params {
				if uses(p.Type) {
					return true
				}
			}
			return false
		}
	}
	return false
}

// callExpr visits a call, and its callee's name.
func (b *builder) callExpr(x *syntax.Call, el ElementID, f *Fact) {
	f.Call = b.call(x)
	if m, ok := x.Fun.(*syntax.Member); ok && f.Call == nil && !x.Invoke && x.Ctor == nil && x.Builtin != types.NotBuiltin {
		f.Call = b.builtinMember(m, x)
		if f.Call != nil {
			f.Call.ImplicitReceiver = b.implicitReceiver(x.Fun, nil, el)
			f.ImplicitReceiver = copyID(f.Call.ImplicitReceiver)
		}
	}
	if f.Call != nil && !x.Invoke && x.Ctor == nil && x.Sym != nil {
		var owner *types.ClassSym
		if !x.Sym.Static {
			owner = x.Sym.Owner
		}
		f.Call.ImplicitReceiver = b.implicitReceiver(x.Fun, owner, el)
		f.ImplicitReceiver = copyID(f.Call.ImplicitReceiver)
		if owner != nil && !x.Sym.Ext {
			var cls *types.ClassSym
			if m, ok := x.Fun.(*syntax.Member); ok && m.Static == nil {
				cls = m.X.Type().C
			} else if f.Call.ImplicitReceiver != nil {
				cls = b.classAt[*f.Call.ImplicitReceiver]
			}
			f.Call.Substituted = substituted(cls, x.Sym)
		}
	}
	// An inner class's constructor called by its name, C() in its outer
	// class, is dispatched on the outer class's instance this is, as
	// kotlinc resolves it: the implicit receiver of the class around the
	// call that is (or extends) C's outer class.
	if f.Call != nil && x.Ctor != nil && x.Ctor.Inner && x.Ctor.Outer != nil {
		f.Call.ImplicitReceiver = b.implicitReceiver(x.Fun, x.Ctor.Outer, el)
		f.ImplicitReceiver = copyID(f.Call.ImplicitReceiver)
	}
	if f.Call != nil && x.Sym != nil && x.Sym.Decl == nil && strings.HasPrefix(f.Call.Name, "kotlin.") {
		f.Builtin = f.Call.Name
	}
	var s uint32
	switch {
	case x.Ctor != nil && x.Sym == nil:
		s = b.sym(x.Ctor)
	case x.Sym != nil && !x.Invoke:
		s = b.sym(x.Sym)
	}
	if x.Invoke {
		b.invokeCallee(x, el)
		return
	}
	if x.Fun == nil {
		return
	}
	fe, ok := b.where[x.Fun]
	if !ok {
		// The checker rewrote f() to this.f() for an implicit receiver:
		// the callee is the call's name. An infix call's, a infix b, is
		// its operation reference, not the operand a.
		k := psi.KindREFERENCE_EXPRESSION
		if x.Infix {
			k = psi.KindOPERATION_REFERENCE
		}
		ref := b.node(el).ChildKind(k)
		fe, ok = ElementID{el.Snapshot, ref.ID()}, ref.Valid()
	}
	if !ok || fe == el {
		return
	}
	// The call is shared: no fact's call changes once it is set.
	cf := Fact{Role: "reference", Symbol: s, Call: f.Call, Builtin: f.Builtin, ImplicitReceiver: f.ImplicitReceiver}
	if x.Sym != nil {
		cf.Deprecated = deprecated(symDeprecation(x.Sym))
	}
	if cf.Deprecated == nil && x.Ctor != nil {
		cf.Deprecated = deprecated(classDeprecation(x.Ctor))
	}
	if x.Sym != nil && x.Sym.Owner == nil && x.Ctor == nil {
		cf.ImportableName = b.funFQ(x.Sym)
	}
	if x.Ctor != nil {
		cf.Classifier = true
		cf.ImportableName = classFQ(x.Ctor)
		if a := b.rec.aliases[x]; a != nil {
			cf.ImportableName = aliasFQ(a)
		}
	}
	b.set(fe, cf)
}

// invokeCallee sets the facts of the property a call of a value of
// function type reads when the checker rewrote it, f() in an inner class
// being outer.f(): the callee, written f, is that property's reference.
func (b *builder) invokeCallee(x *syntax.Call, el ElementID) {
	if id, ok := x.Fun.(*syntax.Ident); ok {
		// r.f() for a value f of an extension function type, which the
		// checker made f(r): the callee names f.
		if _, written := b.where[id]; written {
			return
		}
		ref := b.node(el).ChildKind(psi.KindREFERENCE_EXPRESSION)
		if !ref.Valid() || ref.Text() != id.Name {
			return
		}
		rel := ElementID{el.Snapshot, ref.ID()}
		cf := Fact{UsedAsExpression: true}
		b.ident(id, rel, &cf)
		cf.Type = b.cv.typ(id.Type())
		b.set(rel, cf)
		return
	}
	m, ok := x.Fun.(*syntax.Member)
	if !ok {
		return
	}
	if _, written := b.where[m]; written {
		return
	}
	ref := b.node(el).ChildKind(psi.KindREFERENCE_EXPRESSION)
	if !ref.Valid() || ref.Text() != m.Name {
		return
	}
	cf := Fact{UsedAsExpression: true}
	b.member(m, &cf)
	cf.Type = b.cv.typ(m.Type())
	cf.ImplicitReceiver = b.implicitReceiver(m, nil, el)
	b.set(ElementID{el.Snapshot, ref.ID()}, cf)
}

func (b *builder) funFQ(f *types.FunSym) string {
	if n, ok := b.names[f]; ok {
		return n
	}
	return funFQ(f)
}

// unaryNames are the member operators of built-in unary operators.
var unaryNames = map[syntax.Kind]string{
	syntax.MINUS: "unaryMinus", syntax.PLUS: "unaryPlus", syntax.NOT: "not",
	syntax.INC: "inc", syntax.DEC: "dec",
}

// builtinUnary is the call of a unary operator the checker builds in on
// a primitive operand, Int.unaryMinus and the like; nil for others.
func (b *builder) builtinUnary(op syntax.Kind, operand, result types.Type) *Call {
	name, ok := unaryNames[op]
	operand = operand.NonNull()
	if !ok || !(operand.IsNumeric() || operand == types.CharType || operand == types.BoolType) {
		return nil
	}
	recv := b.cv.typ(operand)
	if recv == nil {
		return nil
	}
	return &Call{Name: recv.Name + "." + name, OwnerClassID: recv.ClassID, Receiver: recv,
		ReturnType: b.cv.typ(result), DeclaredReturnType: b.cv.typ(result)}
}

// binaryNames are the operator functions of the binary operators the
// checker builds in on primitive numbers.
var binaryNames = map[syntax.Kind]string{
	syntax.PLUS: "plus", syntax.MINUS: "minus", syntax.STAR: "times", syntax.SLASH: "div", syntax.PERCENT: "rem",
	syntax.LT: "compareTo", syntax.GT: "compareTo", syntax.LE: "compareTo", syntax.GE: "compareTo",
}

// builtinBinary is the call of a binary operator the checker builds in on
// primitive numbers, a * b of Ints Int.times(other: Int), as kotlinc
// resolves it; nil for others. A comparison is compareTo's, which
// returns an Int whatever the comparison's Boolean.
func (b *builder) builtinBinary(op syntax.Kind, left, right, result types.Type) *Call {
	name, ok := binaryNames[op]
	left, right = left.NonNull(), right.NonNull()
	if !ok || !left.IsNumeric() || !right.IsNumeric() {
		return nil
	}
	recv, param := b.cv.typ(left), b.cv.typ(right)
	if recv == nil || param == nil {
		return nil
	}
	if name == "compareTo" {
		result = types.IntType
	}
	ret := b.cv.typ(result)
	return &Call{Name: recv.Name + "." + name, OwnerClassID: recv.ClassID, Receiver: recv, Parameters: []Type{*param}, ParameterNames: []string{"other"},
		Varargs: []bool{false}, ArgumentMapping: []int{0}, ReturnType: ret, DeclaredReturnType: ret, Operator: true, StableNames: true}
}

// builtinMember is the call of a member function the checker builds in,
// 1.plus(2) or "a".plus(b), which has no symbol: named by its receiver's
// type and its name.
func (b *builder) builtinMember(m *syntax.Member, x *syntax.Call) *Call {
	if m.X == nil {
		return nil
	}
	recv := b.cv.typ(m.X.Type().NonNull())
	if recv == nil || recv.Name == "" {
		return nil
	}
	// Built-ins are Kotlin's, whose parameter names are stable.
	c := &Call{Name: recv.Name + "." + m.Name, OwnerClassID: recv.ClassID, Receiver: recv,
		ReturnType: b.cv.typ(x.Type()), DeclaredReturnType: b.cv.typ(x.Type()),
		ArgumentMapping: make([]int, len(x.Args)), StableNames: true}
	for i := range c.ArgumentMapping {
		c.ArgumentMapping[i] = i
	}
	if names := builtinParamNames(m.Name, len(x.Args)); names != nil {
		for i, a := range x.Args {
			pt := b.cv.typ(builtinParamType(x.Builtin, a.Type()))
			if pt == nil {
				pt = &Type{}
			}
			c.Parameters = append(c.Parameters, *pt)
			c.ParameterNames = append(c.ParameterNames, names[i])
			c.Varargs = append(c.Varargs, false)
		}
	}
	t := m.X.Type()
	switch ext, ok := textExtensions[x.Builtin]; {
	case x.Builtin == types.ToString && len(x.Args) == 0 && !m.Safe && types.MayBeNull(t) && !t.P:
		// toString() of a nullable value is the extension Any?.toString().
		c.Name, c.Extension = "kotlin.toString", true
		c.Receiver = b.cv.typ(t)
		c.DeclaredReceiver = &Type{Name: "kotlin.Any", ClassID: "kotlin/Any", Nullable: true, MarkedNullable: true}
	case ok && m.Name == ext.name:
		// A function of kotlin.text, an extension of String or
		// CharSequence the checker builds in.
		c.Name, c.Extension = "kotlin.text."+m.Name, true
		c.DeclaredReceiver = &Type{Name: ext.recv, ClassID: strings.ReplaceAll(ext.recv, ".", "/")}
	}
	if c.Extension {
		c.OwnerClassID = "" // a top-level function's
	}
	return c
}

// builtinParamNames returns the names of the parameters of a built-in
// member function called with n arguments, as Kotlin declares them, or
// nil if kc doesn't know them: a linter's rule may read the names, as of
// s.substring(a, b), to ask for named arguments.
func builtinParamNames(name string, n int) []string {
	var names []string
	switch name {
	case "substring":
		names = []string{"startIndex", "endIndex"}
	case "get":
		names = []string{"index"}
	case "shl", "shr", "ushr":
		names = []string{"bitCount"}
	case "plus", "minus", "times", "div", "rem", "mod", "floorDiv", "compareTo", "equals",
		"and", "or", "xor", "rangeTo", "rangeUntil":
		names = []string{"other"}
	}
	if n == 0 || n > len(names) {
		return nil
	}
	return names[:n]
}

// builtinParamType returns the declared type of a built-in's parameter
// that takes an argument of type arg.
func builtinParamType(bi types.Builtin, arg types.Type) types.Type {
	switch bi {
	case types.StrSubstring, types.StrGet:
		return types.IntType
	case types.StrPlus:
		return types.AnyType.Nullable()
	}
	return arg.NonNull()
}

// textExtensions are the built-in functions of strings that are
// extensions of kotlin.text, by name, with their declared receiver.
var textExtensions = map[types.Builtin]struct{ name, recv string }{
	types.StrIsEmpty:     {"isEmpty", "kotlin.CharSequence"},
	types.StrUppercase:   {"uppercase", "kotlin.String"},
	types.StrLowercase:   {"lowercase", "kotlin.String"},
	types.StrSubstring:   {"substring", "kotlin.String"},
	types.StrToCharArray: {"toCharArray", "kotlin.String"},
}

// negated gives the prefix expressions folded into negative literals the
// literals' facts, as calls of unaryMinus on the literals' values, in
// the ith file.
func (b *builder) negated(i int) {
	sid := b.snaps[i].ID()
	b.provs[i].Negated(func(id psi.NodeID, lit *syntax.IntLit) {
		el, ok := b.where[lit]
		if !ok {
			return
		}
		src, ok := b.facts[el]
		if !ok || src.Type == nil {
			return
		}
		cp := *src // what it points to is shared: it doesn't change once set
		cp.Element = ElementID{sid, id}
		b.negatedAt[lit] = cp.Element
		// -128 as a Byte is still Int.unaryMinus of 128.
		operand := lit.Type().NonNull()
		if operand == types.ByteType || operand == types.ShortType {
			operand = types.IntType
		}
		cp.Call = b.builtinUnary(syntax.MINUS, operand, lit.Type())
		merge(b.fact(cp.Element), cp)
	})
}

// castPossible reports whether a value of type l may be cast to r: as
// kotlinc's CastDiagnosticsUtil.isCastPossible, whose false is its
// CAST_NEVER_SUCCEEDS warning. Classes are related when one is the
// other's subclass; a final class's instances are only its own, and an
// interface may be implemented by any class that isn't final.
func (b *builder) castPossible(l, r types.Type) bool {
	open := func(t types.Type) bool {
		switch t.K {
		case types.Invalid, types.Any, types.TypeParam, types.TypeVar, types.Range:
			return true
		}
		return false
	}
	if open(l) || open(r) {
		return true
	}
	rNull := r.N || r.P
	if l.K == types.Null {
		return rNull
	}
	if l.K == types.Nothing || r.K == types.Nothing {
		return true
	}
	lt, rt := b.cv.typ(l), b.cv.typ(r)
	if lt == nil || rt == nil {
		return true
	}
	ln, rn := canonical(lt.Name), canonical(rt.Name)
	if ln == rn || slices.ContainsFunc(lt.Supertypes, func(s string) bool { return canonical(s) == rn }) ||
		slices.ContainsFunc(rt.Supertypes, func(s string) bool { return canonical(s) == ln }) {
		return true
	}
	if finalType(l) || finalType(r) {
		return false
	}
	return l.K == types.Class && l.C.Interface || r.K == types.Class && r.C.Interface
}

// canonical returns a type name with no nullability mark.
func canonical(name string) string { return strings.TrimSuffix(name, "?") }

// finalType reports whether type t has no subtypes but itself, as
// kotlinc's !canHaveSubtypes, approximately: a final class, its type
// arguments final too.
func finalType(t types.Type) bool {
	switch t.K {
	case types.Unit, types.Bool, types.Int, types.Long, types.Double, types.Char, types.Float, types.Byte, types.Short, types.String:
		return true
	case types.Class:
		if t.C == nil || !t.C.Final || t.C.Interface {
			return false
		}
		for i := range t.A.Len() {
			if a := t.A.Get(i); a.V != types.Inv || !finalType(a.T) {
				return false
			}
		}
		return true
	}
	return false
}

// equalsCall is the equals call == and != make on a left side of type
// t, as kotlinc resolves it: the first equals(Any?) up t's class's
// supertypes, or Any's, with the ones it overrides as Targets.
func (b *builder) equalsCall(t types.Type) *Call {
	if t.K == types.Invalid || t.K == types.Null || t.K == types.Nothing {
		return nil
	}
	t = t.NonNull()
	anyEq := Call{Name: "kotlin.Any.equals", Parameters: []Type{*b.cv.typ(types.Type{K: types.Any, N: true})}, ParameterNames: []string{"other"}, Varargs: []bool{false},
		DeclaredReturnType: b.cv.typ(types.BoolType), Operator: true, StableNames: true}
	if t.K == types.Class && t.C != nil {
		var eq *types.FunSym
		t.C.Supertypes(func(o *types.ClassSym) bool {
			for _, f := range o.Methods["equals"] {
				if len(f.Params) == 1 && !f.Static && !f.Ext && f.Params[0].Type.K == types.Any {
					eq = f
					return false
				}
			}
			return true
		})
		if eq != nil && eq.Owner != nil && classFQ(eq.Owner) != "kotlin.Any" {
			c := b.funCall(eq)
			c.Targets = b.targets(eq)
			if !slices.ContainsFunc(c.Targets, func(t Call) bool { return t.Name == anyEq.Name }) {
				c.Targets = append(c.Targets, anyEq)
			}
			return &c
		}
		if t.C.Interface || eq == nil || classFQ(eq.Owner) == "kotlin.Any" {
			return &anyEq
		}
	}
	lt := b.cv.typ(t)
	if lt == nil || canonical(lt.Name) == "kotlin.Any" {
		return &anyEq
	}
	c := anyEq
	c.Name = canonical(lt.Name) + ".equals"
	c.Targets = []Call{anyEq}
	return &c
}

// Overridden implements check.OverrideRecorder.
func (r *recorder) Overridden(fn func(*types.FunSym) []*types.FunSym) { r.overridden = fn }

// targets returns the functions f overrides, through every supertype,
// each once: as kotlinc's overriddenTreeUniqueAsSequence, f aside.
func (b *builder) targets(f *types.FunSym) []Call {
	if b.rec.overridden == nil {
		return nil
	}
	var out []Call
	seen := map[*types.FunSym]bool{f: true}
	var walk func(*types.FunSym)
	walk = func(f *types.FunSym) {
		for _, g := range b.rec.overridden(f) {
			if seen[g] {
				continue
			}
			seen[g] = true
			out = append(out, b.funCall(g))
			walk(g)
		}
	}
	walk(f)
	return out
}

// funCall describes function f as a call of it would, with no call's
// arguments, receiver or annotations.
func (b *builder) funCall(f *types.FunSym) Call {
	// One a check of only some files didn't need: a target of a call, of
	// a file not checked.
	check.Inferred(f)
	c := Call{Name: b.funFQ(f), OwnerClassID: classID(f.Owner), Declaration: b.decl(f.Decl), Extension: f.Ext}
	if f.Ext {
		c.DeclaredReceiver = b.cv.typ(f.Recv)
	}
	for _, p := range f.Params {
		pt := b.cv.typ(p.Type)
		if pt == nil {
			pt = &Type{}
		}
		c.Parameters = append(c.Parameters, *pt)
		c.ParameterNames = append(c.ParameterNames, p.Name)
		c.Varargs = append(c.Varargs, p.Vararg)
	}
	c.DeclaredReturnType = b.cv.typ(f.Ret)
	c.TypeParameters = len(f.TypeParams)
	for _, p := range f.TypeParams {
		c.TypeParameterNames = append(c.TypeParameterNames, p.Name)
	}
	c.Suspend, c.Operator = f.Suspend, f.Operator
	c.FromJava = f.Owner != nil && f.Owner.External && f.Owner.KotlinName == "" && f.Decl == nil
	// A function type's invoke has no stable parameter names (FIR's
	// FunctionN is synthetic).
	c.StableNames = !c.FromJava && (f.Owner == nil || !f.Owner.Func)
	return c
}

// call converts a call; nil for none or one with no symbol.
func (b *builder) call(x *syntax.Call) *Call {
	if x == nil {
		return nil
	}
	f := x.Sym
	if f == nil && x.Ctor == nil {
		return nil
	}
	c := &Call{ReturnType: b.cv.typ(x.Type()), ValueInvocation: x.Invoke}
	switch x.Builtin {
	case types.Require, types.Check, types.ErrorCall, types.Todo, types.RequireNotNull, types.CheckNotNull:
		// The checker's own symbol, whose Facade is the exception thrown.
		b.names[f] = "kotlin." + f.Name
	case types.ArrayNew, types.ArrayInit, types.ArrayLiteral, types.EnumValues, types.EnumValueOf, types.ToChar, types.NewString:
		// The checker's built-in array constructors and standard library
		// factories, which have no facade: String(chars) is in kotlin.text,
		// the others in kotlin.
		if f != nil && f.Owner == nil && f.Facade == "" {
			switch {
			case x.Builtin == types.NewString:
				b.names[f] = "kotlin.text." + f.Name
			case (x.Builtin == types.ArrayNew || x.Builtin == types.ArrayInit) && strings.HasSuffix(f.Name, "Array"):
				b.names[f] = "kotlin." + f.Name + ".<init>"
			default:
				b.names[f] = "kotlin." + f.Name
			}
		}
	}
	switch {
	case x.Ctor != nil:
		c.Name = classFQ(x.Ctor) + ".<init>"
		c.OwnerClassID = classID(x.Ctor)
	default:
		c.Name = b.funFQ(f)
		c.OwnerClassID = classID(f.Owner)
	}
	n := len(x.Args)
	if x.ArgMap != nil {
		c.ArgumentMapping = slices.Clone(x.ArgMap)
	} else {
		c.ArgumentMapping = make([]int, n)
		for i := range c.ArgumentMapping {
			c.ArgumentMapping[i] = i
		}
	}
	b.callAnnotations(c, f, x.Ctor)
	if f == nil {
		c.Declaration = b.decl(x.Ctor.Decl)
		return c
	}
	c.Declaration = b.decl(f.Decl)
	if c.Declaration == nil && f.Name == "<init>" && f.Owner != nil {
		c.Declaration = b.decl(f.Owner.Decl)
	}
	c.Extension = f.Ext
	if f.Ext {
		c.DeclaredReceiver = b.cv.typ(f.Recv)
	}
	if m, ok := x.Fun.(*syntax.Member); ok && !x.Invoke && m.Static == nil {
		c.Receiver = b.cv.typ(m.X.Type())
	}
	sig := mappedSignature(f)
	for _, p := range f.Params {
		t := p.Type
		switch {
		case sig != nil && sig.anyParam:
			t = types.AnyType.Nullable()
		case sig != nil:
			t = notPlatformParam(t)
		}
		pt := b.cv.typ(t)
		if pt == nil {
			pt = &Type{}
		}
		c.Parameters = append(c.Parameters, *pt)
		c.ParameterNames = append(c.ParameterNames, p.Name)
		c.Varargs = append(c.Varargs, p.Vararg)
	}
	if f.Name != "<init>" {
		rt := f.Ret
		if sig != nil {
			rt = notPlatformParam(rt)
			if sig.nullable && rt.IsParam() {
				rt = rt.Nullable()
			}
		}
		c.DeclaredReturnType = b.cv.typ(rt)
		// A safe call's value is nullable, the function's result needn't
		// be: x?.asSequence() returns asSequence()'s Sequence<Char>.
		if m, ok := x.Fun.(*syntax.Member); ok && m.Safe && !types.MayBeNull(f.Ret) {
			c.ReturnType = b.cv.typ(x.Type().NonNull())
		}
	}
	c.TypeParameters = len(f.TypeParams)
	for _, p := range f.TypeParams {
		c.TypeParameterNames = append(c.TypeParameterNames, p.Name)
	}
	c.Suspend = f.Suspend
	c.Operator = f.Operator
	c.FromJava = f.Owner != nil && f.Owner.External && f.Owner.KotlinName == "" && f.Decl == nil
	// kotlinc: a function type's invoke has no stable parameter names,
	// whatever names its type spells, called as f(a, b) or f.invoke(a, b).
	c.StableNames = !c.FromJava && !x.Invoke && (f.Owner == nil || !f.Owner.Func)
	if !x.Invoke {
		c.Targets = b.targets(f)
	}
	switch {
	case f.Inline != nil:
		c.Inline = true
		c.Crossinline = slices.Clone(f.Inline.Crossinline)
		c.Noinline = slices.Clone(f.Inline.Noinline)
	case f.Declared != nil:
		c.Inline = true
		c.Crossinline = slices.Clone(f.Declared.Crossinline)
		c.Noinline = slices.Clone(f.Declared.Noinline)
	default:
		if d, ok := f.Decl.(*syntax.FunDecl); ok && d.Inline {
			c.Inline = true
			for _, p := range d.Params {
				c.Crossinline = append(c.Crossinline, p.Crossinline)
				c.Noinline = append(c.Noinline, p.Noinline)
			}
		}
	}
	return c
}

// mappedMember is a member of a Kotlin collection, or of kotlin.Any,
// that a Java class's method implements: nullable when Kotlin's returns
// its type parameter nullable, Map's get(key: K): V?, anyParam when its
// parameter is an Any?, Any's equals(other: Any?).
type mappedMember struct{ nullable, anyParam bool }

// mappedMembers are the members of Kotlin's collections whose
// declarations the facts give a Java method that implements them, by
// the Java interface, name and parameter count. Their type parameters'
// types aren't platform types: K2's JvmMappedScope gives the methods the
// Kotlin members' signatures, HashMap's get(key: K): V?, where kc's
// checker keeps the Java method's, get(key: K!): V!.
var mappedMembers = map[string]map[string]map[int]mappedMember{
	// Any's equals(other: Any?), which Java's equals(Object) overrides:
	// a boxed number's, a String's, any Java class's.
	"java/lang/Object": {
		"equals": {1: {anyParam: true}},
	},
	"java/util/Map": {
		"get":           {1: {nullable: true}},
		"remove":        {1: {nullable: true}},
		"put":           {2: {nullable: true}},
		"containsKey":   {1: {}},
		"containsValue": {1: {}},
		"getOrDefault":  {2: {}},
	},
	"java/util/List": {
		"get":         {1: {}},
		"indexOf":     {1: {}},
		"lastIndexOf": {1: {}},
	},
	"java/util/Collection": {
		"contains": {1: {}},
	},
}

// mappedSignature returns the Kotlin collection member Java method f
// implements, if mappedMembers has it: f is a method of a Java class or
// interface that is, or implements, the member's Java interface, or of
// that interface itself.
func mappedSignature(f *types.FunSym) *mappedMember {
	// A Java collection interface's own method is on the JVM interface,
	// which has the Kotlin collection's name, java.util.Map's
	// kotlin/collections/MutableMap; a mapped built-in's, as
	// java.lang.Object's, has the built-in's.
	if f == nil || f.Static || f.Owner == nil || !f.Owner.External || f.Decl != nil ||
		f.Owner.KotlinName != "" && !strings.HasPrefix(f.Owner.KotlinName, "kotlin/") {
		return nil
	}
	var found *mappedMember
	f.Owner.Supertypes(func(c *types.ClassSym) bool {
		if m, ok := mappedMembers[c.Name][f.Name][len(f.Params)]; ok {
			found = &m
			return false
		}
		return true
	})
	return found
}

// notPlatformParam returns t, a type parameter's platform type, as the
// type parameter itself; any other type as it is.
func notPlatformParam(t types.Type) types.Type {
	if t.IsParam() && t.P {
		t.N, t.P = false, false
	}
	return t
}

// when describes a when expression: as kotlinc's WhenChecker, whether
// its branches cover its subject, an else branch aside, and what they
// miss.
func (b *builder) when(x *syntax.When) *When {
	w := &When{}
	r := b.rec.when[x]
	w.Exhaustive = r.exhaustive
	var st types.Type
	switch {
	case x.Subject != nil:
		st = x.Subject.Type()
	case x.SubjSym != nil:
		st = x.SubjSym.Type
	default:
		return w
	}
	switch {
	case st.K == types.Class && st.C.Entries != nil:
		w.Category = "enum class"
	case st.K == types.Class && st.C.Sealed:
		w.Category = "sealed class"
	case st.K == types.Bool:
		w.Category = "boolean"
	}
	if w.Exhaustive {
		return w
	}
	var names []string
	var isTargets []*types.ClassSym
	null, trueSeen, falseSeen := false, false, false
	for _, br := range x.Branches {
		for _, c := range br.Conds {
			switch {
			case c.Is:
				if c.Target.K == types.Class {
					isTargets = append(isTargets, c.Target.C)
				}
				if c.Target.N {
					null = true
				}
			case c.X != nil && !c.In && !c.NotIn:
				switch v := c.X.(type) {
				case *syntax.NullLit:
					null = true
				case *syntax.BoolLit:
					if v.Val {
						trueSeen = true
					} else {
						falseSeen = true
					}
				case *syntax.Member:
					names = append(names, v.Name)
					if v.Object != nil {
						isTargets = append(isTargets, v.Object)
					}
				case *syntax.Ident:
					names = append(names, v.Name)
					if v.Object != nil {
						isTargets = append(isTargets, v.Object)
					}
				}
			}
		}
	}
	switch w.Category {
	case "enum class":
		for _, e := range st.C.Entries {
			if !slices.Contains(names, e) {
				w.Missing = append(w.Missing, e)
			}
		}
	case "sealed class":
		w.Missing = missingSubclasses(st.C, isTargets)
	case "boolean":
		if !trueSeen {
			w.Missing = append(w.Missing, "true")
		}
		if !falseSeen {
			w.Missing = append(w.Missing, "false")
		}
	}
	if (st.N || st.P) && !null && w.Category != "" {
		w.Missing = append(w.Missing, "null")
	}
	return w
}

// missingSubclasses returns the subclasses of sealed class c that no
// branch covers, as kotlinc names them: is S, or O for an object.
func missingSubclasses(c *types.ClassSym, covered []*types.ClassSym) []string {
	var out []string
	var walk func(c *types.ClassSym, depth int) bool
	// walk reports whether c is covered, adding what isn't of it.
	walk = func(c *types.ClassSym, depth int) bool {
		for _, t := range covered {
			if c.IsSubclassOf(t) {
				return true
			}
		}
		if c.Sealed && depth < 16 {
			var missing []string
			saved := out
			out = nil
			all := true
			for _, s := range c.Subclasses {
				if !walk(s, depth+1) {
					all = false
				}
			}
			missing, out = out, saved
			if all {
				return true
			}
			if depth > 0 && len(missing) == len(c.Subclasses) && !c.Abstract {
				out = append(out, caseName(c))
			} else {
				out = append(out, missing...)
			}
			return false
		}
		out = append(out, caseName(c))
		return false
	}
	walk(c, 0)
	return out
}

func caseName(c *types.ClassSym) string {
	if c.Object {
		return c.DisplayName()
	}
	return "is " + c.DisplayName()
}

// returnTarget sets the function or lambda a return leaves.
func (b *builder) returnTarget(x *syntax.Jump, el ElementID) {
	if x.Lambda != nil {
		if t, ok := b.where[x.Lambda]; ok {
			// A labeled lambda is recorded on its label: target the
			// lambda itself.
			n := b.node(t)
			for n.Valid() && isWrapper(n.NumericKind()) {
				n = inner(n)
			}
			if n.Valid() {
				t.Node = n.ID()
			}
			b.fact(el).ReturnTarget = &t
			return
		}
	}
	for p := b.node(el).Parent(); p.Valid(); p = p.Parent() {
		switch p.NumericKind() {
		case psi.KindFUN, psi.KindPROPERTY_ACCESSOR:
			b.fact(el).ReturnTarget = &ElementID{el.Snapshot, p.ID()}
			return
		}
	}
}

// receiverTarget sets the declaration whose receiver a this is.
func (b *builder) receiverTarget(x *syntax.This, el ElementID) {
	if t := b.thisTarget(x); t != nil {
		b.fact(el).ReceiverTarget = t
	}
}

// thisTarget returns the declaration whose receiver this is: a lambda
// with a receiver or an extension function, by the local the checker
// keeps it in, or else the class of its type.
func (b *builder) thisTarget(x *syntax.This) *ElementID {
	if x.Recv != nil {
		if t, ok := b.receivers[x.Recv]; ok {
			return &t
		}
	}
	if t := x.Type(); t.K == types.Class && t.C != nil {
		return b.decl(t.C.Decl)
	}
	return nil
}

// implicitReceiver returns the declaration that provides the receiver
// that fun, the callee or property el names, takes without one being
// written: the receiver of this.f the checker wrote for f, or, for a
// member of owner named alone, the innermost class or object around el
// that is an owner.
func (b *builder) implicitReceiver(fun syntax.Expr, owner *types.ClassSym, el ElementID) *ElementID {
	switch x := fun.(type) {
	case *syntax.Member:
		if th, ok := x.X.(*syntax.This); ok {
			if _, written := b.where[th]; !written {
				return b.thisTarget(th)
			}
		}
	case *syntax.Ident:
		if owner == nil {
			return nil
		}
		for n := b.node(el).Parent(); n.Valid(); n = n.Parent() {
			id := ElementID{el.Snapshot, n.ID()}
			if c := b.classAt[id]; c != nil && c.IsSubclassOf(owner) {
				return &id
			}
		}
	}
	return nil
}

// wrapperKinds are the psi nodes that wrap an expression, whose value
// they are: their facts are the inner expression's.
func isWrapper(k psi.Kind) bool {
	switch k {
	case psi.KindDOT_QUALIFIED_EXPRESSION, psi.KindSAFE_ACCESS_EXPRESSION, psi.KindPARENTHESIZED,
		psi.KindANNOTATED_EXPRESSION, psi.KindLABELED_EXPRESSION:
		return true
	}
	return false
}

// inner returns the expression a wrapper wraps: its last child that
// isn't a token.
func inner(n psi.NodeRef) psi.NodeRef {
	var last psi.NodeRef
	for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
		if !c.IsLeaf() && !c.IsTrivia() {
			last = c
		}
	}
	return last
}

// top returns the outermost wrapper whose value n is, or n.
func top(n psi.NodeRef) psi.NodeRef {
	for {
		p := n.Parent()
		if !p.Valid() || !isWrapper(p.NumericKind()) || inner(p).ID() != n.ID() {
			return n
		}
		n = p
	}
}

// usedAsExpression sets which expressions' values are used: what the
// checker reported of statements, and all expressions that aren't
// statements; in a file, whose statements the checker reported are
// stmts.
func (b *builder) usedAsExpression(stmts []syntax.Stmt) {
	reported := map[ElementID]bool{}
	for _, s := range stmts {
		used := b.rec.stmt[s]
		var n any = s
		if es, ok := s.(*syntax.ExprStmt); ok {
			n = es.X
		}
		el, ok := b.where[n]
		if lit, isLit := n.(*syntax.IntLit); isLit {
			if p, folded := b.negatedAt[lit]; folded {
				el, ok = p, true
			}
		}
		if ok {
			t := top(b.node(el))
			reported[ElementID{el.Snapshot, t.ID()}] = used
		}
	}
	for el, f := range b.facts {
		if f.Role != "expression" && f.Role != "reference" {
			continue
		}
		t := top(b.node(el))
		tel := ElementID{el.Snapshot, t.ID()}
		if used, ok := reported[tel]; ok {
			f.UsedAsExpression = used
			continue
		}
		f.UsedAsExpression = t.Parent().NumericKind() != psi.KindBLOCK
	}
}

// wrappers gives wrappers their inner expressions' facts, innermost
// first, in the ith file.
func (b *builder) wrappers(i int) {
	s := b.snaps[i]
	for id := psi.NodeID(s.NodeCount()); id >= 1; id-- {
		n := s.Node(id)
		if !isWrapper(n.NumericKind()) {
			continue
		}
		in := inner(n)
		if !in.Valid() {
			continue
		}
		src, ok := b.facts[ElementID{s.ID(), in.ID()}]
		if !ok {
			continue
		}
		el := ElementID{s.ID(), id}
		cp := *src // what it points to is shared: it doesn't change once set
		cp.Element = el
		merge(b.fact(el), cp)
	}
}

// unreachable marks the code the checker found can't run where kotlinc's
// extra UnreachableCodeChecker reports it (UNREACHABLE_CODE): the
// statements, expressions and declarations it reports; dead, in a file.
func (b *builder) unreachable(dead []any) {
	for _, n := range dead {
		if es, ok := n.(*syntax.ExprStmt); ok {
			n = es.X
		}
		if el, ok := b.where[n]; ok {
			t := top(b.node(el))
			b.fact(ElementID{el.Snapshot, t.ID()}).Unreachable = true
		}
	}
}

// annotations types the callees of the annotations the checker resolved:
// the USER_TYPE and TYPE_REFERENCE of each entry's CONSTRUCTOR_CALLEE,
// in the ith file.
func (b *builder) annotations(i int) {
	f := b.files[i]
	for at, cls := range b.rec.annots[f] {
		id := b.provs[i].Annotation(at)
		if id == 0 {
			continue
		}
		n := b.snaps[i].Node(id)
		ct := b.cv.typ(types.ClassType(cls))
		sid := b.snaps[i].ID()
		if ct == nil {
			continue
		}
		if n.NumericKind() == psi.KindCALL_EXPRESSION {
			// A nested annotation, ReplaceWith("x") in @Deprecated: a
			// constructor call of its class.
			b.set(ElementID{sid, n.ID()}, Fact{Role: "expression", Type: ct})
			if callee := n.ChildKind(psi.KindREFERENCE_EXPRESSION); callee.Valid() {
				b.set(ElementID{sid, callee.ID()}, Fact{Role: "reference", Classifier: true, ImportableName: classFQ(cls)})
			}
			continue
		}
		ref := n.ChildKind(psi.KindCONSTRUCTOR_CALLEE).ChildKind(psi.KindTYPE_REFERENCE)
		if !ref.Valid() {
			continue
		}
		b.set(ElementID{sid, ref.ID()}, Fact{Role: "type", Type: ct})
		if u := ref.ChildKind(psi.KindUSER_TYPE); u.Valid() {
			b.set(ElementID{sid, u.ID()}, Fact{Role: "type", Type: ct, Deprecated: deprecated(classDeprecation(cls))})
		}
	}
}

// symbols describes the interned symbols. Converting their types may
// intern more.
func (b *builder) symbols() {
	for i := 0; i < len(b.syms); i++ {
		b.res.symbols = append(b.res.symbols, b.symbol(uint32(i+1), b.syms[i]))
	}
}

func (b *builder) symbol(id uint32, s any) Symbol {
	sym := Symbol{ID: id}
	switch s := s.(type) {
	case *types.ClassSym:
		sym.Kind = "class"
		sym.Name = s.Name
		sym.QualifiedName = classFQ(s)
		if s.Outer != nil {
			sym.Owner = s.Outer.Name
		}
		if t := b.cv.typ(s.This()); t != nil {
			sym.Type = *t
		}
		sym.Declaration = b.decl(s.Decl)
		sym.Supertypes = slices.Clone(b.cv.supertypesOf(s))
		b.classMembers(s, &sym)
	case *types.FunSym:
		sym.Kind = "function"
		if s.Name == "<init>" {
			sym.Kind = "constructor"
		}
		sym.Name = s.Name
		sym.QualifiedName = b.funFQ(s)
		if s.Owner != nil {
			sym.Owner = s.Owner.Name
		}
		if t := b.cv.typ(s.Ret); t != nil {
			sym.Type = *t
		}
		sym.Declaration = b.decl(s.Decl)
		if sym.Declaration == nil && s.Name == "<init>" && s.Owner != nil {
			sym.Declaration = b.decl(s.Owner.Decl)
		}
		b.errorTypeOf(&sym, s.Ret)
	case *types.VarSym:
		switch s.Kind {
		case types.Local:
			sym.Kind = "local"
		case types.Param:
			sym.Kind = "parameter"
		default:
			sym.Kind = "property"
		}
		sym.Name = s.Name
		sym.Shadowed = s.Shadowed
		sym.QualifiedName = varFQ(s)
		if s.Owner != nil {
			sym.Owner = s.Owner.Name
		}
		if t := b.cv.typ(s.Type); t != nil {
			sym.Type = *t
		}
		sym.Declaration = b.decl(s.Decl)
		if el, ok := b.varDecls[s]; ok && sym.Declaration == nil {
			sym.Declaration = &el
		}
		b.errorTypeOf(&sym, s.Type)
	}
	return sym
}

// classMembers sets what c's member scope holds, as kotlinc's
// unsubstitutedMemberScope does: c's and its supertypes' members that
// nothing else in the hierarchy overrides, kotlin.Any's open members and
// c's nested classes. HasAbstractMembers and HasConcreteMembers report
// whether any of them is abstract, or not.
func (b *builder) classMembers(c *types.ClassSym, sym *Symbol) {
	if c.Super != nil && c.Super.Abstract && !c.Super.Interface {
		sym.HasAbstractSuperclass = true
	}
	var funs []*types.FunSym
	var props []*types.VarSym
	hidden := map[*types.FunSym]bool{}
	var hide func(f *types.FunSym)
	hide = func(f *types.FunSym) {
		if b.rec.overridden == nil {
			return
		}
		for _, o := range b.rec.overridden(f) {
			if !hidden[o] {
				hidden[o] = true
				hide(o)
			}
		}
	}
	c.Supertypes(func(s *types.ClassSym) bool {
		if s.KotlinName == "kotlin/Any" || s.Name == "java/lang/Object" {
			return true
		}
		for _, fs := range s.Methods {
			for _, f := range fs {
				if f.Static || f.Name == "<init>" {
					continue
				}
				funs = append(funs, f)
				hide(f)
			}
		}
		for _, p := range s.Props {
			if p.Kind == types.Prop {
				props = append(props, p)
			}
		}
		return true
	})
	// kotlin.Any's equals, hashCode and toString are open unless the
	// hierarchy re-declares them abstract.
	anyOpen := map[string]bool{"equals/1": true, "hashCode/0": true, "toString/0": true}
	member := func(abstract bool) {
		if abstract {
			sym.HasAbstractMembers = true
		} else {
			sym.HasConcreteMembers = true
		}
	}
	for _, f := range funs {
		if hidden[f] {
			continue
		}
		member(f.Abstract)
		if f.Abstract {
			delete(anyOpen, f.Name+"/"+strconv.Itoa(len(f.Params)))
		}
	}
	if len(anyOpen) > 0 {
		sym.HasConcreteMembers = true
	}
	// A property is overridden by a same-named one in a subclass.
	for _, p := range props {
		overridden := false
		for _, q := range props {
			if q != p && q.Name == p.Name && q.Owner != p.Owner && q.Owner.IsSubclassOf(p.Owner) {
				overridden = true
				break
			}
		}
		if !overridden {
			member(p.Abstract)
		}
	}
	for _, n := range c.Nested {
		member(n.Abstract)
	}
}

// operatorCall returns the first operator call of stmts, which the
// checker rewrote a compound assignment, x++ or x-- into; nil if none.
func operatorCall(stmts []syntax.Stmt) *syntax.Call {
	var c *syntax.Call
	for _, st := range stmts {
		syntax.Inspect(st, func(n any) bool {
			if c != nil {
				return false
			}
			switch x := n.(type) {
			case *syntax.Call:
				if x.Operator && x.Sym != nil {
					c = x
				}
			case *syntax.Binary:
				c = x.Call
			case *syntax.Unary:
				c = x.Call
			}
			return c == nil
		})
		if c != nil {
			break
		}
	}
	return c
}

// refCall returns the call of the function, or constructor, that callable
// reference l names, which the checker made l's body; nil for a
// property.
func refCall(l *syntax.Lambda) *syntax.Call {
	if l.KFun != nil {
		return l.KFun
	}
	var c *syntax.Call
	syntax.Inspect(l.Body, func(n any) bool {
		if x, ok := n.(*syntax.Call); ok && c == nil {
			switch {
			case x.Sym != nil && x.Sym.Name == l.Ref.Name && !x.Invoke:
				c = x
			case x.Ctor != nil:
				c = x
			}
		}
		return c == nil
	})
	return c
}

// refProp returns the symbol of the property that callable reference l
// names, as kotlinc resolves the reference: the property of its
// KProperty object, or the read of it the checker made l's body, p0.p
// for C::p, whose expected type is a function type. 0 if it reads none.
func (b *builder) refProp(l *syntax.Lambda) uint32 {
	if k := l.KProp; k != nil {
		switch {
		case k.Prop != nil:
			return b.sym(k.Prop)
		case k.Getter != nil:
			if v := b.libExtProp(k.Getter, l.Ref.Name, true); v != nil {
				return b.sym(v)
			}
			return b.getterSym(k.Getter)
		}
	}
	var s uint32
	read := func(prop *types.VarSym, getter *types.FunSym) {
		switch {
		case prop != nil && (prop.Kind == types.Prop || prop.Kind == types.Global):
			s = b.sym(prop)
		case getter != nil:
			if v := b.libExtProp(getter, l.Ref.Name, true); v != nil {
				s = b.sym(v)
			} else {
				s = b.getterSym(getter)
			}
		}
	}
	syntax.Inspect(l.Body, func(n any) bool {
		switch x := n.(type) {
		case *syntax.Member:
			if x.Name == l.Ref.Name {
				read(x.Prop, x.Getter)
			}
		case *syntax.Ident:
			switch {
			case x.Name != l.Ref.Name:
			case x.Member != nil:
				read(x.Member.Prop, x.Member.Getter)
			default:
				read(x.Sym, x.Getter)
			}
		}
		return s == 0
	})
	return s
}

// suspendCall describes suspend { ... }, which kc reads as a lambda with
// the suspend modifier, as Kotlin does: the call of the inline function
// kotlin.suspend, whose block is noinline.
func (b *builder) suspendCall(l *syntax.Lambda, el ElementID) {
	n := b.node(el)
	for n.Valid() && n.NumericKind() != psi.KindCALL_EXPRESSION {
		if k := n.NumericKind(); k != psi.KindLAMBDA_EXPRESSION && k != psi.KindLAMBDA_ARGUMENT {
			return
		}
		n = n.Parent()
	}
	t := b.cv.typ(l.Type())
	if !n.Valid() || t == nil {
		return
	}
	r := &Type{Name: "R", Parameter: true}
	c := &Call{
		Name:               "kotlin.suspend",
		Parameters:         []Type{*t},
		ParameterNames:     []string{"block"},
		Varargs:            []bool{false},
		ArgumentMapping:    []int{0},
		ReturnType:         t,
		DeclaredReturnType: &Type{Name: "kotlin.coroutines.SuspendFunction0", Suspend: true, Arguments: []Type{*r}},
		TypeParameters:     1,
		TypeParameterNames: []string{"R"},
		Annotations:        []string{"kotlin.internal.InlineOnly"},
		Inline:             true,
		StableNames:        true,
		Crossinline:        []bool{false},
		Noinline:           []bool{true},
	}
	call := ElementID{el.Snapshot, n.ID()}
	b.set(call, Fact{Role: "expression", Type: t, Call: c, Builtin: c.Name})
	if callee := n.ChildKind(psi.KindREFERENCE_EXPRESSION); callee.Valid() {
		b.set(ElementID{el.Snapshot, callee.ID()}, Fact{Role: "reference", Call: c, Builtin: c.Name, ImportableName: c.Name})
	}
}

// memberImports sets the symbol of the name each of a file's explicit
// imports of a member, imps, ends with, as FIR resolves it: YEAR of import
// java.util.GregorianCalendar.YEAR is Calendar's static field. A
// property compiled from Kotlin is the property, not its getter.
func (b *builder) memberImports(imps []*syntax.Import) {
	for _, imp := range imps {
		el, s := b.where[imp], b.rec.memberImports[imp]
		path := b.node(el).ChildKind(psi.KindDOT_QUALIFIED_EXPRESSION)
		var name psi.NodeRef
		for c := path.FirstChild(); c.Valid(); c = c.NextSibling() {
			if c.NumericKind() == psi.KindREFERENCE_EXPRESSION {
				name = c
			}
		}
		if !name.Valid() {
			continue
		}
		var sym uint32
		if kp, ok := s.(*types.KProp); ok {
			sym = b.getterSym(kp.Getter)
			if v := b.libExtProp(kp.Getter, imp.Path[strings.LastIndexByte(imp.Path, '.')+1:], true); v != nil {
				sym = b.sym(v)
			}
		} else {
			sym = b.sym(s)
		}
		b.set(ElementID{el.Snapshot, name.ID()}, Fact{Role: "reference", Symbol: sym})
	}
}

// packages sets Package on the names of packages that qualify a
// reference to a top-level declaration in a file, whose AST nodes
// entries are: kotlin and kotlin.math in kotlin.math.floor(x), p in
// p.Outer.Inner().
func (b *builder) packages(entries []entry) {
	for _, e := range entries {
		switch x := e.n.(type) {
		case *syntax.Call:
			m, ok := x.Fun.(*syntax.Member)
			switch {
			case !ok || x.Invoke:
			case x.Ctor != nil:
				b.qualifier(m.X, classPackage(x.Ctor))
			case x.Sym != nil && x.Sym.Owner == nil && !x.Sym.Ext:
				b.qualifier(m.X, kotlinPackage(x.Sym.Pkg, x.Sym.Facade))
			}
		case *syntax.Member:
			switch {
			case x.Static != nil && !x.EvalX:
				b.qualifier(x.X, classPackage(x.Static))
			case x.Object != nil:
				b.qualifier(x.X, classPackage(x.Object))
			case x.Prop != nil && x.Prop.Kind == types.Global:
				b.qualifier(x.X, kotlinPackage(x.Prop.Pkg, x.Prop.Facade))
			}
		}
	}
}

// qualifier sets Package on the part of x that spells pkg, and on the
// parts of that that spell its parents. The rest of x names classes.
func (b *builder) qualifier(x syntax.Expr, pkg string) {
	if pkg == "" {
		return
	}
	for {
		m, ok := x.(*syntax.Member)
		if !ok || !strings.HasPrefix(dotted(x), pkg+".") {
			break
		}
		x = m.X
	}
	if dotted(x) != pkg {
		return
	}
	for x != nil {
		el, ok := b.where[x]
		if !ok {
			return
		}
		f := b.fact(el)
		if f.Symbol != 0 || f.Type != nil || f.Classifier || f.Call != nil {
			return
		}
		f.Package = dotted(x)
		m, ok := x.(*syntax.Member)
		if !ok {
			return
		}
		x = m.X
	}
}

// dotted returns the dotted name x spells, a.b.c, or "".
func dotted(x syntax.Expr) string {
	switch x := x.(type) {
	case *syntax.Ident:
		return x.Name
	case *syntax.Member:
		if q := dotted(x.X); q != "" && !x.Safe {
			return q + "." + x.Name
		}
	}
	return ""
}

// classPackage returns the dotted package of a class.
func classPackage(c *types.ClassSym) string {
	for c.Outer != nil {
		c = c.Outer
	}
	if c.KotlinName != "" {
		return facadePackage(c.KotlinName)
	}
	return facadePackage(c.Name)
}

// errorType is the type of what kc couldn't resolve, in a file with
// errors.
var errorType = Type{Error: true}

// setErrors tells the builder the errors the sources have: the files
// with errors, and where in them the checker reported a name it couldn't
// resolve (unresolved).
func (b *builder) setErrors(errs []*syntax.Error) {
	byPath := make(map[string]psi.SnapshotID, len(b.snaps))
	for _, s := range b.snaps {
		byPath[s.Path()] = s.ID()
	}
	b.errFiles = map[psi.SnapshotID]bool{}
	b.unresolvedAt = map[psi.SnapshotID]map[syntax.Pos]bool{}
	for _, e := range errs {
		id, ok := byPath[e.File]
		if !ok || e.Severity == syntax.SevWarning {
			continue
		}
		b.errFiles[id] = true
		// A name an ambiguous call calls resolves to nothing, as FIR has
		// it (check.Options.Ambiguous).
		if e.Name == "UNRESOLVED_REFERENCE" || e.Name == "OVERLOAD_RESOLUTION_AMBIGUITY" {
			if b.unresolvedAt[id] == nil {
				b.unresolvedAt[id] = map[syntax.Pos]bool{}
			}
			b.unresolvedAt[id][e.Pos] = true
		}
	}
}

// errorTypeOf gives sym, declared in a file with errors, an Error type if
// t, its type, is one kc couldn't resolve.
func (b *builder) errorTypeOf(sym *Symbol, t types.Type) {
	if t.K == types.Invalid && sym.Type.Name == "" && sym.Declaration != nil && b.errFiles[sym.Declaration.Snapshot] {
		sym.Type = errorType
	}
}

// unresolved marks the names the checker reported it couldn't resolve,
// the calls whose callees they are and the qualified expressions whose
// selectors either is (Fact.Unresolved): the reference expressions that
// start where an UNRESOLVED_REFERENCE error is and have no symbol; in
// the file of snapshot id.
func (b *builder) unresolved(id psi.SnapshotID) {
	at := b.unresolvedAt[id]
	if at == nil {
		return
	}
	snap := b.snapAt[id]
	src := snap.Source()
	line, lineStart := 1, 0
	next := 0 // the offset up to which line and lineStart are known
	pos := func(off int) syntax.Pos {
		for ; next < off; next++ {
			if src[next] == '\n' {
				line, lineStart = line+1, next+1
			}
		}
		return syntax.Pos{Line: line, Col: off - lineStart + 1}
	}
	for nid := psi.NodeID(1); int(nid) <= snap.NodeCount(); nid++ {
		n := snap.Node(nid)
		if n.NumericKind() != psi.KindREFERENCE_EXPRESSION || !at[pos(n.Range().Start)] {
			continue
		}
		el := ElementID{id, nid}
		if f := b.facts[el]; f != nil && (f.Symbol != 0 || f.Call != nil) {
			continue
		}
		b.markUnresolved(el, "reference")
		// The call whose callee it is, and the qualified expression
		// whose selector the name or the call is.
		sel := n
		if p := n.Parent(); p.NumericKind() == psi.KindCALL_EXPRESSION && p.FirstChild().ID() == nid {
			if f := b.facts[ElementID{id, p.ID()}]; f == nil || f.Call == nil {
				b.markUnresolved(ElementID{id, p.ID()}, "expression")
				sel = p
			}
		}
		if p := sel.Parent(); p.NumericKind() == psi.KindDOT_QUALIFIED_EXPRESSION || p.NumericKind() == psi.KindSAFE_ACCESS_EXPRESSION {
			if lastChild(p).ID() == sel.ID() {
				if f := b.facts[ElementID{id, p.ID()}]; f == nil || f.Call == nil && f.Symbol == 0 {
					b.markUnresolved(ElementID{id, p.ID()}, "expression")
				}
			}
		}
	}
}

// markUnresolved sets el's fact Unresolved, of an Error type.
func (b *builder) markUnresolved(el ElementID, role string) {
	f := b.fact(el)
	if f.Role == "" {
		f.Role = role
	}
	f.Unresolved = true
	if f.Type == nil {
		f.Type = &errorType
	}
}

// lastChild is n's last child that isn't trivia.
func lastChild(n psi.NodeRef) psi.NodeRef {
	var last psi.NodeRef
	for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
		if !c.IsTrivia() {
			last = c
		}
	}
	return last
}

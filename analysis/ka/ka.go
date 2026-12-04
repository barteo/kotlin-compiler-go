// Package ka is the Go half of kc's implementation of the Kotlin Analysis
// API (docs/analysis-api.md): a session over a module's sources whose
// snapshots, one per KSP round, answer the queries the JVM half (jvm/kc-aa)
// makes through libkc. A Model reads the class path's classes on demand
// (Model.Class) until it is closed.
//
// A Session holds a module's configuration. Update checks the module's
// sources as they are now and returns a Model, which is immutable and safe
// for concurrent use. A Model so far knows the declarations of the sources
// and their annotations: what the M0.4 vertical slice needs.
package ka

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/barteo/kotlin-compiler-go/analysis"
	"github.com/barteo/kotlin-compiler-go/analysis/internal/facts"
	"github.com/barteo/kotlin-compiler-go/internal/check"
	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/driver"
	"github.com/barteo/kotlin-compiler-go/internal/javasrc"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// Config describes a module: its class path, JDK and name, as for package
// analysis.
type Config = analysis.Config

// Session is a module whose sources Update checks. Its updates share the
// class path's classes that they read, as do the sessions of a process
// whose configurations and jars are the same; Close releases them.
type Session struct {
	cfg Config
	// facts is set if updates check the bodies too, and build package
	// analysis's facts of the sources (Model.Facts): see OpenFacts.
	facts bool
	// fragments are the module's multiplatform fragments (OpenFacts).
	fragments []Fragment

	mu  sync.Mutex
	lib *shared // the library of the last Update, unless it has Java sources
}

// Close releases the class path the session's updates read. The models
// it returned can still be used until they are closed.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lib == nil {
		return nil
	}
	err := s.lib.release()
	s.lib = nil
	return err
}

// library returns the library for an update, which the caller must
// release.
func (s *Session) library() (*shared, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lib != nil {
		s.lib.retain()
		return s.lib, nil
	}
	l, err := acquire(s.cfg)
	if err != nil {
		return nil, err
	}
	if !l.lib.cp.HasSources() {
		l.retain()
		s.lib = l
	}
	return l, nil
}

// PlainView is whether a facts session without fragments gives the
// sources of a multiplatform module the facts of its plain view
// (plainView), as FIR has them in one module, which is how stock
// detekt-cli analyzes them.
var PlainView = true

// Open returns a session for the module cfg describes.
func Open(cfg Config) *Session { return &Session{cfg: cfg} }

// OpenFacts returns a session for the module cfg describes whose updates
// check the sources' bodies too, as package analysis does, and give their
// Models package analysis's facts of the sources (Model.Facts), from the
// same check. Its updates check every file, and don't reuse an earlier
// check: they are for a linter's one look at a module, not KSP's rounds.
func OpenFacts(cfg Config) *Session { return &Session{cfg: cfg, facts: true} }

// OpenFragments is OpenFacts for a multiplatform module of fragments: the
// files of a fragment that doesn't see every actual declaration have the
// facts of a check of their own (Fragment).
func OpenFragments(cfg Config, fragments []Fragment) *Session {
	return &Session{cfg: cfg, facts: true, fragments: fragments}
}

// Source is a source file: its path and, if Text is nil, the file at Path
// is read.
type Source struct {
	Path string
	Text *string
}

// text returns the source's text, its line separators "\n" as the JVM's
// PSI of it has them (psi.SourceText).
func (src Source) text() (string, error) {
	if src.Text != nil {
		return psi.SourceText([]byte(*src.Text)), nil
	}
	b, err := os.ReadFile(src.Path)
	if err != nil {
		return "", fmt.Errorf("ka: %w", err)
	}
	return psi.SourceText(b), nil
}

// Kind is the kind of a declaration.
type Kind uint8

// The kinds of declarations. The numbers are part of libkc's ABI: append
// only.
const (
	KindClass Kind = iota + 1
	KindInterface
	KindObject
	KindEnumClass
	KindAnnotationClass
	KindEnumEntry
	KindFunction
	KindProperty
	KindTypeAlias
	KindConstructor
	KindValueParameter
	KindTypeParameter
	// KindJavaField is a Java class's field.
	KindJavaField
	// KindDestructuring is a local destructuring declaration, val (a, b)
	// = e: Params are its entries, local properties, and Annotations
	// the declaration's own.
	KindDestructuring
)

// Visibility is a declaration's visibility. The numbers are part of
// libkc's ABI.
type Visibility uint8

const (
	Public Visibility = iota
	Private
	Protected
	Internal
	// PackagePrivate is a Java declaration's package visibility.
	PackagePrivate
	// Local is a local declaration's.
	Local
)

// Modality is a declaration's modality. The numbers are part of libkc's
// ABI.
type Modality uint8

const (
	ModalityFinal Modality = iota
	ModalityOpen
	ModalityAbstract
	ModalitySealed
)

// Flags are a declaration's modifiers, as a bit set. The bits are part of
// libkc's ABI: append only.
type Flags uint32

const (
	FlagCompanion Flags = 1 << iota
	FlagData
	FlagInner
	FlagValue
	FlagFun // a fun interface
	FlagExpect
	FlagActual
	FlagInline
	FlagSuspend
	FlagOperator
	FlagInfix
	FlagTailrec
	FlagExternal
	FlagConst
	FlagLateinit
	FlagMutable // a var, or a val or var constructor parameter's property
	FlagVararg
	FlagNoinline
	FlagCrossinline
	FlagHasDefault // a value parameter with a default value
	FlagOverride
	FlagReified
	FlagJava    // a declaration of a Java class
	FlagStatic  // a Java class's static member or nested class, or a library Kotlin class's nested class that isn't inner
	FlagPrimary // a class's primary constructor
	// FlagBackingField is set on a property that has a backing field: one
	// with a default accessor or one that uses field, not abstract and not
	// delegated; in a library, one whose metadata names its field.
	FlagBackingField
	// FlagJavaSource is set on a class of the module's Java sources.
	FlagJavaSource
)

// Model is the declarations of a module's sources as they were when Update
// made it.
type Model struct {
	Files []*File
	// Diagnostics are the errors in the sources, in file order. A Model
	// has the facts of sources with errors too: a declaration with a
	// syntax error is left out (a class keeps its other members), and an
	// unresolved annotation has no class ID.
	Diagnostics []Diagnostic
	// Check identifies the check the model's files and diagnostics come
	// from: an update that reuses a check whole returns a model with the
	// same Check, and the same Files and Diagnostics, as the update that
	// made it. A client that kept what it built from that model may keep
	// using it.
	Check uint64
	// Facts are package analysis's facts of the sources, from the
	// update's check, if the session is OpenFacts's; nil otherwise, or if
	// an error kc can't place in a file stops them. As package analysis's
	// own, they are built despite the errors the checker finds, for what
	// it resolved: each File's Facts says how far its facts go.
	Facts *analysis.Result

	lib       *library // the class path's classes; see Class
	shared    *shared  // lib, which Close releases
	closeOnce sync.Once
}

// Diagnostic is an error in the sources.
type Diagnostic struct {
	Path      string
	Line, Col int
	Message   string
	// Feature names the Kotlin feature kc doesn't support, if that is
	// the error.
	Feature string
}

// File is a source file.
type File struct {
	Path    string
	Package string // dotted; "" for the default package
	// Snapshot is the file's parse; nodes are its psi node IDs.
	Snapshot    *psi.Snapshot
	Annotations []Annotation // @file: annotations
	Decls       []*Decl      // top-level declarations, in source order
	// Lookups are the names the file's code looks up in packages and
	// classes, for incremental processing, sorted: what Kotlin's lookup
	// tracker records for it, and more. A file with syntax errors has
	// none.
	Lookups []Lookup
	// Facts says how far Model.Facts cover the file.
	Facts FactStatus
}

// FactStatus says how far a model's facts cover a file.
type FactStatus uint8

const (
	// FactsNone: the file has no facts. A model without facts, a file
	// with a syntax error, one that uses a feature kc doesn't support,
	// and one the checker had to leave out have none, as package
	// analysis has none for them.
	FactsNone FactStatus = iota
	// FactsComplete: the file has no errors, and its facts are all that
	// kc resolved in it.
	FactsComplete
	// FactsPartial: the checker found errors in the file, and its facts
	// are what it resolved despite them. A node without a fact is then
	// unknown, not absent.
	FactsPartial
)

// Lookup is a name looked up in a scope: a package, a.b ("" for the
// default package), or a class, a.b.Outer.Inner.
type Lookup struct {
	Scope string
	Kind  LookupKind
	Name  string
}

// LookupKind is the kind of scope a Lookup searched.
type LookupKind uint8

const (
	PackageLookup LookupKind = iota // a package
	ClassLookup                     // a class: its members and nested classes
)

// Decl is a declaration in the sources.
type Decl struct {
	Kind Kind
	Name string
	// Node is the psi node that declares it: a CLASS, OBJECT_DECLARATION,
	// FUN, PROPERTY, TYPEALIAS, PRIMARY_CONSTRUCTOR, SECONDARY_CONSTRUCTOR,
	// VALUE_PARAMETER, TYPE_PARAMETER or ENUM_ENTRY.
	Node psi.NodeID
	// ClassID is a class's class ID, as Kotlin's ClassId.asString():
	// a/b/Outer.Inner.
	ClassID    string
	Visibility Visibility
	Modality   Modality
	Flags      Flags
	// Variance is a type parameter's declaration-site variance.
	Variance    Variance
	Annotations []Annotation
	// Type is a property's, a value parameter's (a vararg's element
	// type), a function's return type, or a type alias's expansion; nil
	// for the others, and where the checker didn't get to it.
	Type *Type
	// Receiver is an extension's receiver type.
	Receiver *Type
	// Supertypes are a class's direct supertypes, as written (kotlin/Any
	// if none is), and Bounds a type parameter's upper bounds (none for
	// Any?).
	Supertypes []*Type
	Bounds     []*Type
	TypeParams []*Decl
	// Params are a function's or constructor's value parameters.
	Params []*Decl
	// Members are a class's declared members: constructors, properties
	// (those of its primary constructor's val and var parameters too),
	// functions, nested classes and enum entries, in source order with
	// the primary constructor first.
	Members []*Decl
	// Default is the default value of an annotation class's
	// constructor's parameter, if it has one, and a const val's value.
	Default *Value
	// Locals are the local variables, destructuring declarations,
	// functions and classes written directly in a function's or a
	// constructor's body, or in a property's accessors' bodies, in source
	// order: what an Analysis API client lists as its declarations. Their
	// visibility is Local, and a local class has no ClassID.
	Locals []*Decl
	// Module is a library Kotlin class's or top-level callable's module
	// name, from its metadata; "" for "main" and for the others.
	Module string
	// Inheritors are a library sealed class's direct subclasses, as its
	// metadata lists them; nil for the others (a source sealed class's
	// are found from the sources).
	Inheritors []string
	// FieldType is the type of a source property's explicit backing
	// field, field: T = init, if it narrows the property's; nil for the
	// others, whose field has the property's type.
	FieldType *Type
	// Contexts are a function's or a property's context parameters,
	// context(a: A, _: B), of kind KindValueParameter; an unnamed one's
	// name is _.
	Contexts []*Decl
}

// Annotation is an annotation in the sources.
type Annotation struct {
	// ClassID is its class's class ID, or "" if the checker didn't
	// resolve it.
	ClassID string
	Node    psi.NodeID // the ANNOTATION_ENTRY
	Target  string     // the use-site target as written: get, field, file...; or ""
	// Implied is set when Target isn't written but Kotlin's default rule
	// chose it: "field", for an annotation of a property that may be on
	// its backing field and not on the property.
	Implied bool
	// Args are its arguments as written, in the order written, as
	// the checker evaluated them; none if it couldn't.
	Args []NamedValue
	// TypeArgs are the type arguments written, @A<String>, as the
	// checker resolved them; nil for a star projection.
	TypeArgs []*Type
	// Alias is the class ID of the typealias the annotation names its
	// class by, @Alias; "" if it names the class.
	Alias string
}

// Update checks the module's sources and returns their model. Errors in
// the sources don't stop it: they are the Model's Diagnostics.
func (s *Session) Update(ctx context.Context, sources []Source) (*Model, error) {
	tm := NewTimer()
	defer tm.Print(fmt.Sprintf("update files=%d", len(sources)))
	jobs := max(s.cfg.Jobs, 1)
	major, valid := cf.TargetMajor(s.cfg.JVMTarget)
	if !valid {
		return nil, fmt.Errorf("ka: unsupported JVM target %q: 1.8, or 9 to 28", s.cfg.JVMTarget)
	}
	api, valid := check.ParseAPIMode(s.cfg.ExplicitAPIMode)
	if !valid {
		return nil, fmt.Errorf("ka: invalid explicit API mode %q: disable, warning or strict", s.cfg.ExplicitAPIMode)
	}
	// What every check of the update checks for: the module's JVM target,
	// none if it sets none, and explicit API mode.
	base := check.Options{JVMTarget: major, NoJVMTarget: s.cfg.JVMTarget == "", ExplicitAPI: api}
	var javaSources []Source
	sources = slices.DeleteFunc(slices.Clone(sources), func(src Source) bool {
		if strings.HasSuffix(src.Path, ".java") {
			javaSources = append(javaSources, src)
			return true
		}
		return false
	})
	texts := make([]string, len(sources)+len(javaSources))
	readErrs := make([]error, len(texts))
	all := slices.Concat(sources, javaSources)
	parallel(len(all), jobs, func(i int) { texts[i], readErrs[i] = all[i].text() })
	if err := errors.Join(readErrs...); err != nil {
		return nil, err
	}
	tm.Mark("read")
	// The results of the last checks are kept: an update of the same
	// files with the same texts reuses one whole, and the others reuse
	// the parses of the files whose texts are the same (reuse.go).
	paths := make([]string, len(all))
	for i, src := range all {
		paths[i] = src.Path
	}
	// The library of the class path, which the module's Java sources, if
	// any, are put over for each check (library.withJava).
	sl, err := s.library()
	if err != nil {
		return nil, err
	}
	cache := &sl.checks
	// A check is reused only by an update that checks for the same JVM
	// target and explicit API mode.
	reuseKey := fmt.Sprintf("target=%d none=%v api=%d", base.JVMTarget, base.NoJVMTarget, base.ExplicitAPI)
	prev, whole := cache.find(reuseKey, paths, texts)
	if s.facts {
		whole = false
	}
	if whole {
		tm.Mark("reused")
		lib := sl.lib
		if prev.lib != nil {
			lib = prev.lib
		}
		return &Model{lib: lib, shared: sl, Files: prev.files, Diagnostics: prev.diags, Check: prev.check}, nil
	}
	javaTexts := texts[len(sources):]
	texts = texts[:len(sources)]
	snaps := make([]*psi.Snapshot, len(sources))
	parallel(len(sources), jobs, func(i int) {
		if snap := prev.snapshot(sources[i].Path, texts[i]); snap != nil {
			snaps[i] = snap
			return
		}
		snaps[i] = psi.Parse(sources[i].Path, texts[i])
	})
	javaFiles := make([]*javasrc.File, len(javaSources))
	javaErrs := make([]error, len(javaSources))
	parallel(len(javaSources), jobs, func(i int) {
		javaFiles[i], javaErrs[i] = javasrc.Parse(javaSources[i].Path, javaTexts[i])
	})
	tm.Mark("parse")
	ml := sl.lib // the Model's library
	var java *driver.JavaSources
	var javaDiags []Diagnostic
	if len(javaSources) > 0 {
		// A file kc can't parse is left out: its classes aren't the model's.
		// One with malformed members keeps the rest of them.
		var parsed []*javasrc.File
		for i, f := range javaFiles {
			if f != nil {
				parsed = append(parsed, f)
			}
			if javaErrs[i] != nil {
				javaDiags = append(javaDiags, Diagnostic{Path: javaSources[i].Path, Line: 1, Col: 1, Message: javaErrs[i].Error()})
			}
		}
		ml = sl.lib.withJava(parsed)
		java = ml.java
	}
	lib := ml.lib
	m := &Model{lib: ml, shared: sl, Diagnostics: javaDiags, Check: checkIDs.Add(1)}
	ok := false
	defer func() {
		if !ok {
			m.Close()
		}
	}()
	tm.Mark("open")
	files, provs, broken, ex := lowerAll(snaps, m, jobs, false, s.facts)
	if java != nil {
		java.SetKotlin(files)
	}
	tm.Mark("lower")
	// An update whose changed files declare what they did, and whose
	// other files are those of the check before, checks only the changed
	// files and keeps the others' models (reuse.go).
	// One whose changed files declare something else checks those
	// files and the ones that look up what they declare, until the
	// models of the files it checks besides the changed ones are as they
	// were, or it would check too many (declEdits, dependents).
	var only map[*syntax.File]bool
	var dirty map[int]bool
	// A session with facts checks everything every time: its facts, and
	// each file's FactStatus, are built from one check of all the files,
	// and aren't kept for an update to reuse.
	if len(broken) == 0 && !s.facts {
		if changed := prev.bodyEdits(paths, sources, texts, javaTexts, snaps); changed != nil {
			incrementalUpdates.Add(1)
			only = map[*syntax.File]bool{}
			for _, i := range changed {
				only[files[i]] = true
			}
		} else if dirty = prev.declEdits(paths, sources, texts, javaTexts, snaps, files); dirty != nil {
			declUpdates.Add(1)
		}
	}
	for {
		if dirty != nil {
			only = map[*syntax.File]bool{}
			for i := range dirty {
				only[files[i]] = true
			}
		}
		// The declarations of the files' second view, checked first: the
		// library keeps what the last check gave the Java sources.
		var others []otherFile
		if ex.paired {
			var err error
			if others, err = otherView(ctx, snaps, m.lib, lib, java, jobs, base, files, only, s.facts); err != nil {
				return nil, err
			}
		}
		rec, checkErrs, err := checkFiles(ctx, files, lib, jobs, base, only, namesIn(snaps, files, only), s.facts, !s.facts)
		if !rec.bodies.IsZero() {
			tm.MarkAt("signatures", rec.bodies)
		}
		tm.Mark("bodies")
		if _, crashed := err.(checkPanic); crashed && len(broken) > 0 {
			// The checker can't take a file with syntax errors: check the
			// others, and model the broken ones from syntax alone.
			files, provs, _, ex = lowerAll(snaps, nil, jobs, false, s.facts)
			if java != nil {
				java.SetKotlin(files)
			}
			var clean []*syntax.File
			for i, f := range files {
				if !broken[i] {
					clean = append(clean, f)
				}
			}
			rec, checkErrs, err = checkFiles(ctx, clean, lib, jobs, base, nil, nil, false, !s.facts)
		}
		if err != nil {
			return nil, err
		}
		if only != nil {
			// The kept diagnostics of the files not checked: the Java
			// sources' are the same, as their texts are, and are kept with
			// them.
			m.Diagnostics = nil
			checkedPaths := map[string]bool{}
			for f := range only {
				checkedPaths[f.Path] = true
			}
			for _, d := range prev.diags {
				if !checkedPaths[d.Path] {
					m.Diagnostics = append(m.Diagnostics, d)
				}
			}
		}
		for _, e := range checkErrs {
			m.Diagnostics = append(m.Diagnostics, diagnostic(e.File, e))
		}
		slices.SortStableFunc(m.Diagnostics, func(a, b Diagnostic) int {
			return cmp.Or(cmp.Compare(index(snaps, a.Path), index(snaps, b.Path)),
				cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col))
		})
		if others != nil {
			// The second view's lookups, up front: the files' models are built on several goroutines.
			for i, f := range files {
				if only == nil || only[f] {
					rec.lookups[f] = append(rec.lookups[f], others[i].lookups...)
				}
			}
		}
		// The facts and the files' models only read what the check
		// found, so the facts are built on a goroutine of their own while
		// the files' models are built on the others.
		// They are built despite the errors the checker finds, as package
		// analysis builds its own, but not for the files it has none of
		// (factSkip).
		var factsDone chan any
		var fb *factBuild
		if rec.facts != nil {
			fb = newFactBuild(snaps, files, provs, rec.facts, ml.cp, checkErrs, broken, m.Diagnostics)
		}
		if fb != nil && !SerialModel {
			factsDone = make(chan any, 1)
			go func() {
				defer func() { factsDone <- recover() }()
				fb.run()
			}()
		}
		m.Files = make([]*File, len(files))
		build := func(i int) {
			f := files[i]
			if only != nil && !only[f] {
				m.Files[i] = prev.files[i]
				return
			}
			b := newFileBuilder(f, snaps[i], provs[i], rec, m.lib)
			b.inherited = ex.defaults
			mf := &File{Path: snaps[i].Path(), Package: f.Package, Snapshot: snaps[i], Lookups: rec.fileLookups(f)}
			mf.Annotations = b.annotations(f.Annotations)
			pkg := strings.ReplaceAll(f.Package, ".", "/")
			for _, d := range f.Decls {
				if md := b.decl(d, nil, pkg+"/"); md != nil {
					mf.Decls = append(mf.Decls, md)
				}
			}
			if others != nil {
				// In the place they are written.
				for _, md := range others[i].decls {
					j := slices.IndexFunc(mf.Decls, func(o *Decl) bool { return o.Node > md.Node })
					if j < 0 {
						j = len(mf.Decls)
					}
					mf.Decls = slices.Insert(mf.Decls, j, md)
				}
			}
			m.Files[i] = mf
		}
		if !SerialModel {
			eachFile(len(files), jobs, build)
		} else {
			for i := range files {
				build(i)
			}
		}
		tm.Mark("model")
		if factsDone != nil {
			if p := <-factsDone; p != nil {
				panic(p)
			}
		} else if fb != nil {
			fb.run()
		}
		if fb != nil {
			fb.apply(m)
			tm.Mark("facts")
		}
		if dirty == nil {
			break
		}
		more := prev.dependents(dirty, m.Files, texts)
		if len(more) == 0 {
			break
		}
		// Check again, as the checker leaves its marks on the files.
		for i := range more {
			dirty[i] = true
		}
		if len(dirty)*maxDirtyShare > len(sources) {
			dirty, only = nil, nil
		}
		files, provs, _, ex = lowerAll(snaps, nil, jobs, false, s.facts)
		m.Diagnostics, m.Files = javaDiags, nil
		tm.Mark("lower")
	}
	switch {
	case !s.facts || !ex.paired:
	case len(s.fragments) > 0:
		s.fragmentFacts(ctx, m, snaps, lib, java, jobs, base, files)
		tm.Mark("fragments")
	case PlainView:
		plainFacts(ctx, m, snaps, lib, java, jobs, base, files)
		tm.Mark("plain view")
	}
	if cache != nil && !s.facts {
		c := &checked{check: m.Check, key: reuseKey, paths: paths, texts: slices.Concat(texts, javaTexts), files: m.Files, diags: m.Diagnostics,
			clean: len(broken) == 0,
			snaps: make(map[string]checkedSnap, len(sources))}
		for i, src := range sources {
			c.snaps[src.Path] = checkedSnap{texts[i], snaps[i]}
		}
		if java != nil {
			c.lib = ml
		}
		cache.keep(c)
	}
	ok = true
	return m, nil
}

// namesIn returns the identifiers in the snapshots of the files in only,
// those of files: the names of what they may need the omitted types of
// (check.Options.Infer).
func namesIn(snaps []*psi.Snapshot, files []*syntax.File, only map[*syntax.File]bool) map[string]bool {
	if only == nil {
		return nil
	}
	names := map[string]bool{}
	for i, f := range files {
		if !only[f] {
			continue
		}
		snap := snaps[i]
		for id := psi.NodeID(1); int(id) <= snap.NodeCount(); id++ {
			if n := snap.Node(id); n.NumericKind() == psi.KindIDENTIFIER {
				names[strings.Trim(n.Text(), "`")] = true
			}
		}
	}
	return names
}

// lowerAll lowers snaps to their first or second view (keepExpects),
// adding their errors to m if it isn't nil, and reports which have errors.
// With bodies, the views are for a check of the bodies too.
func lowerAll(snaps []*psi.Snapshot, m *Model, jobs int, second, bodies bool) ([]*syntax.File, []*lower.Provenance, map[int]bool, *expects) {
	return lowerView(snaps, m, jobs, second, bodies, nil)
}

// lowerView is lowerAll, for the view of a fragment if visible isn't nil
// (keepExpects).
func lowerView(snaps []*psi.Snapshot, m *Model, jobs int, second, bodies bool, visible []bool) ([]*syntax.File, []*lower.Provenance, map[int]bool, *expects) {
	files := make([]*syntax.File, len(snaps))
	provs := make([]*lower.Provenance, len(snaps))
	errLists := make([][]*syntax.Error, len(snaps))
	parallel(len(snaps), jobs, func(i int) {
		files[i], provs[i], errLists[i] = lower.File(snaps[i])
	})
	if traceLowered != nil {
		for _, f := range files {
			if f != nil {
				traceLowered(f)
			}
		}
	}
	ex := keepExpects(files, second, bodies, visible)
	broken := map[int]bool{}
	for i, snap := range snaps {
		errs := errLists[i]
		if len(errs) > 0 {
			broken[i] = true
		}
		if m != nil {
			for _, e := range errs {
				m.Diagnostics = append(m.Diagnostics, diagnostic(snap.Path(), e))
			}
		}
	}
	return files, provs, broken, ex
}

// traceLowered, if it isn't nil, gets each file lowered, for tests.
var traceLowered func(*syntax.File)

// otherFile is what a file's second view adds to its model: the
// declarations it has in place of the first's, and its lookups.
type otherFile struct {
	decls   []*Decl
	lookups []Lookup
}

// otherView returns what the second view (keepExpects) of each of the
// files first adds to its model: nothing for a file that isn't in only, if
// only isn't nil. The second view is lowered and checked for that alone,
// and a check that crashes leaves it out. bodies is lowerAll's.
func otherView(ctx context.Context, snaps []*psi.Snapshot, ml *library, lib *check.Library, java *driver.JavaSources, jobs int, base check.Options, first []*syntax.File, only map[*syntax.File]bool, bodies bool) ([]otherFile, error) {
	files, provs, _, ex := lowerAll(snaps, nil, jobs, true, bodies)
	if java != nil {
		java.SetKotlin(files)
		defer java.SetKotlin(first)
	}
	var checked map[*syntax.File]bool
	if only != nil {
		checked = map[*syntax.File]bool{}
		for i, f := range first {
			if only[f] {
				checked[files[i]] = true
			}
		}
	}
	rec, _, err := checkFiles(ctx, files, lib, jobs, base, checked, namesIn(snaps, files, checked), false, !bodies)
	if _, crashed := err.(checkPanic); crashed {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]otherFile, len(files))
	for i, f := range files {
		if checked != nil && !checked[f] {
			continue
		}
		out[i].lookups = rec.lookups[f]
		b := newFileBuilder(f, snaps[i], provs[i], rec, ml)
		pkg := strings.ReplaceAll(f.Package, ".", "/")
		for _, d := range f.Decls {
			if !ex.other[d] {
				continue
			}
			if md := b.decl(d, nil, pkg+"/"); md != nil {
				out[i].decls = append(out[i].decls, md)
			}
		}
	}
	return out, nil
}

// parallel runs fn(i) for i in [0, n) on up to jobs goroutines.
func parallel(n, jobs int, fn func(i int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(max(jobs, 1), n) {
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

// checkPanic is a checker crash, which only sources with syntax errors are
// expected to cause.
// Its message ends with the stack from where the checker panicked.
type checkPanic struct {
	v     any
	stack string
}

func (p checkPanic) Error() string { return fmt.Sprintf("ka: checker panic: %v\n%s", p.v, p.stack) }

// panicStack returns the frames of the goroutine's stack below the
// panic call, at most 16 of them.
func panicStack() string {
	s := string(debug.Stack())
	if i := strings.Index(s, "\npanic("); i >= 0 {
		s = s[i+1:]
		if j := strings.Index(s, "\n\t"); j >= 0 {
			if k := strings.IndexByte(s[j+2:], '\n'); k >= 0 {
				s = s[j+2+k+1:] // drop panic's own frame
			}
		}
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > 32 {
		lines = lines[:32]
	}
	return strings.Join(lines, "\n")
}

// checkFiles checks files with base's options (the module's JVM target,
// Config.JVMTarget, whether it sets none, and explicit API mode,
// Config.ExplicitAPIMode); with withFacts, their bodies too, and rec's
// facts recorder hears what package analysis builds its facts from.
//
// A session with facts records no lookups (lookups is false): it checks
// all its files every time, and its models' lookups, which only find the
// files an incremental update dirties, aren't read.
func checkFiles(ctx context.Context, files []*syntax.File, lib *check.Library, jobs int, base check.Options, only map[*syntax.File]bool, infer map[string]bool, withFacts, lookups bool) (rec *recorder, errs []*syntax.Error, err error) {
	rec = &recorder{annots: map[*syntax.File]map[syntax.Pos]*types.ClassSym{},
		values: map[*syntax.File]map[syntax.Pos][]syntax.AnnotationValue{}, refs: map[*syntax.TypeRef]types.Type{},
		aliases: map[*syntax.TypeRef]*types.AliasSym{}, annotAliases: map[*syntax.File]map[syntax.Pos]*types.AliasSym{},
		lookups: map[*syntax.File][]Lookup{}, noLookups: !lookups}
	if withFacts {
		rec.facts = facts.NewRecorder()
	}
	defer func() {
		if v := recover(); v != nil {
			err = checkPanic{v, panicStack()}
		}
	}()
	errs, err = check.CheckOptions(ctx, files, lib, jobs, rec, check.Options{Signatures: !withFacts, DeadCode: withFacts, Only: only, Infer: infer, JVMTarget: base.JVMTarget, NoJVMTarget: base.NoJVMTarget, ExplicitAPI: base.ExplicitAPI, Ambiguous: base.Ambiguous})
	return rec, errs, err
}

func index(snaps []*psi.Snapshot, path string) int {
	return slices.IndexFunc(snaps, func(s *psi.Snapshot) bool { return s.Path() == path })
}

func diagnostic(path string, e *syntax.Error) Diagnostic {
	if e.File != "" {
		path = e.File
	}
	return Diagnostic{Path: path, Line: e.Pos.Line, Col: e.Pos.Col, Message: e.Msg, Feature: e.Feature}
}

// recorder keeps the classes the checker resolves annotations to; the
// other reports aren't needed yet.
type recorder struct {
	annots map[*syntax.File]map[syntax.Pos]*types.ClassSym
	// values are the arguments of the annotations, as the checker
	// evaluated them.
	values map[*syntax.File]map[syntax.Pos][]syntax.AnnotationValue
	mu     sync.Mutex
	refs   map[*syntax.TypeRef]types.Type // the types written, as resolved
	// aliases are the typealiases the types written name.
	aliases map[*syntax.TypeRef]*types.AliasSym
	// annotAliases are the typealiases annotations name their classes by.
	annotAliases map[*syntax.File]map[syntax.Pos]*types.AliasSym
	// bodies is when the checker started the bodies.
	bodies time.Time
	// lookups are the files' lookups, as the checker reports them, unless
	// noLookups: then the checker reports none (RecordsLookups).
	lookups   map[*syntax.File][]Lookup
	noLookups bool
	// facts is package analysis's recorder, which hears what this one
	// does, if the session builds facts; nil otherwise.
	facts facts.Recorder
}

// Overridden implements check.OverrideRecorder, for the facts.
func (r *recorder) Overridden(fn func(*types.FunSym) []*types.FunSym) {
	if r.facts != nil {
		r.facts.Overridden(fn)
	}
}

// RecordsLookups tells the checker whether to report lookups.
func (r *recorder) RecordsLookups() bool { return !r.noLookups }

func (r *recorder) Lookup(f *syntax.File, scope string, kind check.LookupKind, name string) {
	k := PackageLookup
	if kind == check.ClassLookup {
		k = ClassLookup
	}
	r.mu.Lock()
	r.lookups[f] = append(r.lookups[f], Lookup{Scope: scope, Kind: k, Name: name})
	r.mu.Unlock()
}

// fileLookups returns f's lookups, sorted and without duplicates.
func (r *recorder) fileLookups(f *syntax.File) []Lookup {
	ls := r.lookups[f]
	slices.SortFunc(ls, func(a, b Lookup) int {
		return cmp.Or(cmp.Compare(a.Scope, b.Scope), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
	})
	return slices.Compact(ls)
}

func (r *recorder) Bodies() { r.bodies = time.Now() }

func (r *recorder) Alias(x any, a *types.AliasSym) {
	if r.facts != nil {
		r.facts.Alias(x, a)
	}
	if ref, ok := x.(*syntax.TypeRef); ok {
		r.mu.Lock()
		r.aliases[ref] = a
		r.mu.Unlock()
	}
}

func (r *recorder) AnnotationAlias(f *syntax.File, a *syntax.Annotation, alias *types.AliasSym) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.annotAliases[f]
	if m == nil {
		m = map[syntax.Pos]*types.AliasSym{}
		r.annotAliases[f] = m
	}
	m[a.P] = alias
}

func (r *recorder) TypeRef(ref *syntax.TypeRef, t types.Type) {
	if r.facts != nil {
		r.facts.TypeRef(ref, t)
	}
	r.mu.Lock()
	r.refs[ref] = t
	r.mu.Unlock()
}

func (r *recorder) Annotation(f *syntax.File, a *syntax.Annotation, cls *types.ClassSym) {
	if r.facts != nil {
		r.facts.Annotation(f, a, cls)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.annots[f]
	if m == nil {
		m = map[syntax.Pos]*types.ClassSym{}
		r.annots[f] = m
	}
	m[a.P] = cls
}
func (r *recorder) AnnotationValues(f *syntax.File, a *syntax.Annotation, values []syntax.AnnotationValue) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.values[f]
	if m == nil {
		m = map[syntax.Pos][]syntax.AnnotationValue{}
		r.values[f] = m
	}
	m[a.P] = values
}

// The reports only the facts need.

func (r *recorder) When(x *syntax.When, covered, valueUsed bool) {
	if r.facts != nil {
		r.facts.When(x, covered, valueUsed)
	}
}

func (r *recorder) Stmt(st syntax.Stmt, valueUsed bool) {
	if r.facts != nil {
		r.facts.Stmt(st, valueUsed)
	}
}

func (r *recorder) Unreachable(st syntax.Stmt) {
	if r.facts != nil {
		r.facts.Unreachable(st)
	}
}

// MemberImport implements check.ImportRecorder, for the facts.
func (r *recorder) MemberImport(imp *syntax.Import, sym any) {
	if r.facts != nil {
		r.facts.MemberImport(imp, sym)
	}
}

// DeadCode implements check.DeadCodeRecorder, for the facts.
func (r *recorder) DeadCode(n any) {
	if r.facts != nil {
		r.facts.DeadCode(n)
	}
}

func (r *recorder) Elvis(x *syntax.Binary, nonNullLeftSubtypeRight bool) {
	if r.facts != nil {
		r.facts.Elvis(x, nonNullLeftSubtypeRight)
	}
}

func (r *recorder) StmtType(x syntax.Expr, t types.Type) {
	if r.facts != nil {
		r.facts.StmtType(x, t)
	}
}

// SerialModel is whether Update builds the files' models one after
// another and the facts after them, instead of on several goroutines and
// alongside each other. KC_SERIAL_MODEL sets it, to time it.
var SerialModel = os.Getenv("KC_SERIAL_MODEL") != ""

// eachFile runs f(0) ... f(n-1) on at most jobs goroutines, files in
// order of their index, and returns when all have.
func eachFile(n, jobs int, f func(int)) {
	jobs = max(1, min(jobs, n))
	if jobs == 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed any
	for range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if p := recover(); p != nil {
					mu.Lock()
					if failed == nil {
						failed = p
					}
					mu.Unlock()
				}
			}()
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				f(i)
			}
		}()
	}
	wg.Wait()
	if failed != nil {
		panic(failed)
	}
}

type fileBuilder struct {
	f      *syntax.File
	snap   *psi.Snapshot
	prov   *lower.Provenance
	annots map[syntax.Pos]*types.ClassSym
	values map[syntax.Pos][]syntax.AnnotationValue
	refs   map[*syntax.TypeRef]types.Type
	// aliases are the typealiases the types written name.
	aliases map[*syntax.TypeRef]*types.AliasSym
	// annotAliases are the typealiases the file's annotations name their
	// classes by, by position.
	annotAliases map[syntax.Pos]*types.AliasSym
	lib          *library // the class path's classes, for defaultAlias
	// tparams are the TYPE_PARAMETER nodes of the file's type
	// parameters, which their types point to.
	tparams map[*types.TypeParamSym]psi.NodeID
	lines   []int // the byte offsets the source's lines start at, once needed
	// inherited are the default values that the parameters of actual
	// declarations have from their expect declarations (expects.defaults).
	inherited map[syntax.Expr]bool
}

// newFileBuilder returns the builder of the model of f, lowered from snap
// and checked with rec.
func newFileBuilder(f *syntax.File, snap *psi.Snapshot, prov *lower.Provenance, rec *recorder, lib *library) *fileBuilder {
	return &fileBuilder{f: f, snap: snap, prov: prov, annots: rec.annots[f], values: rec.values[f], refs: rec.refs, aliases: rec.aliases, annotAliases: rec.annotAliases[f], lib: lib,
		tparams: map[*types.TypeParamSym]psi.NodeID{}}
}

func (b *fileBuilder) annotations(as []syntax.Annotation) []Annotation {
	var out []Annotation
	for i := range as {
		if a := &as[i]; !a.Implicit {
			out = append(out, b.annotation(a))
		}
	}
	return out
}

// annotation returns the model of annotation a.
func (b *fileBuilder) annotation(a *syntax.Annotation) Annotation {
	values, ok := b.values[a.P]
	if !ok {
		values = a.Values
	}
	m := Annotation{ClassID: classID(b.annotationClass(a)), Node: b.prov.Annotation(a.P), Target: a.Target,
		Args: b.args(a, values), TypeArgs: b.annotationTypeArgs(a)}
	if al := b.annotAliases[a.P]; al != nil {
		m.Alias = aliasID(al)
	}
	return m
}

// annotationTypeArgs returns the models of a's type arguments.
func (b *fileBuilder) annotationTypeArgs(a *syntax.Annotation) []*Type {
	var out []*Type
	for _, ta := range a.TypeArgs {
		out = append(out, b.written(ta.Type))
	}
	return out
}

// annotationClass returns the class of annotation a, or nil.
func (b *fileBuilder) annotationClass(a *syntax.Annotation) *types.ClassSym {
	if a.Class != nil {
		return a.Class
	}
	if a.Source != nil {
		return a.Source
	}
	return b.annots[a.P]
}

func visibility(v syntax.Visibility) Visibility {
	switch v {
	case syntax.Private:
		return Private
	case syntax.Protected:
		return Protected
	case syntax.Internal:
		return Internal
	}
	return Public
}

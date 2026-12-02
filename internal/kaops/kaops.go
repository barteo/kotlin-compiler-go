// Package kaops registers libkc's Analysis API operations (internal/kcabi)
// on package analysis/ka. Messages are in package wire's format; the
// layouts below are mirrored by jvm/kc-aa's KcModel.
//
// OpKaOpen: config → session handle
//
//	config  = jdkHome:String noJDK:Bool moduleName:String jobs:Uint
//	          n:Uint classPath:String*n m:Uint friendPath:String*m
//	          facts:Bool k:Uint optIn:String*k jvmTarget:String
//	          explicitAPI:String
//
// With facts, the session is ka.OpenFacts's: its updates check the
// sources' bodies too and their models have facts (OpKaFacts, facts.go).
// optIn are the module's -opt-in markers, and jvmTarget its -jvm-target
// ("" if it sets none: 1.8, without kotlinc's checks that need a target). facts, optIn and jvmTarget were appended to the layout, so
// a config that ends after the friend paths is read as without facts and
// without -opt-ins, and one that ends after the opt-ins as for 1.8.
// explicitAPI is its -Xexplicit-api mode ("" is disable), appended after
// jvmTarget the same way.
//
// OpKaUpdate: session:Int n:Uint path:String*n k:Uint kept:Uint*k → model
//
//	model   = handle:Int check:Uint same:Bool [n:Uint file*n m:Uint diag*m]
//	file    = path:String package:String annots decls lookups nodes:Uint kinds:Uint
//	decls   = n:Uint decl*n
//	decl    = kind:Uint name:String node:Uint classID:String visibility:Uint
//	          modality:Uint flags:Uint variance:Uint type receiver:type
//	          supertypes:types bounds:types
//	          annots typeParams:decls params:decls members:decls
//	          default:value locals:decls module:String
//	          n:Uint inheritor:String*n
//	types   = n:Uint type*n
//	type    = kind:Uint [classID:String tflags:Uint param:Uint name:String
//	          contexts:Uint n:Uint (variance:Uint type)*n abbrev:type annots]
//	annots  = n:Uint annot*n
//	annot   = classID:String node:Uint target:String implied:Uint n:Uint (name:String value)*n
//	          typeArgs:types
//	value   = kind:Uint [node:Uint
//	          const: ckind:Uint [bits:Int | float:Uint | str:String]
//	          | enum: classID:String entry:String | class: type
//	          | annotation: annot | array: n:Uint value*n]
//	diag    = path:String line:Uint col:Uint message:String feature:String
//	lookups = n:Uint (scope:String kind:Uint name:String)*n
//
// check is the model's ka Model.Check. kept are the checks whose models
// the caller kept what it built from; if check is one of them, same is
// set and the files and diagnostics, which are that model's, are left out.
//
// lookups are the names a file looks up (ka's File.Lookups), for
// incremental processing; kind is a ka LookupKind. nodes is the number of
// the file's psi nodes and kinds the hash of their kinds in preorder
// (psi.Snapshot.KindSequenceHash), which the JVM checks its PSI against.
//
// An unresolved annotation has classID "".
//
// A value of kind 0 is none, and has nothing after its kind: a
// declaration without a default. Otherwise kind is a ka ValueKind, and
// an unsupported value has only its node. ckind is a ka ConstKind: a
// Null has nothing after it, a Float or a Double has the bits of its
// float64, a String its str, and the others their bits.
//
// kind, visibility, modality, flags and variance are ka's Kind,
// Visibility, Modality, Flags and Variance. A type of kind 0 is none,
// and has nothing after its kind: a declaration without a type or
// receiver, or a star projection's argument. Otherwise kind is a ka
// TypeKind, and tflags a bit set: 1 nullable, 2 flexible, 4 definitely
// non-null, 8 extension function type. abbrev is the typealias type the
// type was written as, or none, and annots the type's annotations as
// written, @A T.
//
// OpKaClose: handle:Int → nothing. It releases a session or a model, and
// the class path a model reads.
//
// OpKaHandles: nothing → n:Uint. It returns the number of sessions and
// models that are open, for tests of what a host leaves open.
//
// OpKaTrim: nothing → nothing. It closes the class paths no session or
// model uses, which are otherwise kept for the next session, with the
// results of their last checks.
//
// OpKaClass: model:Int classID:String → n:Uint decl*n
//
// It returns the model of a class of the class path (ka's Model.Class),
// its nested classes among its members; n is 0 if there is no such class
// and 1 otherwise. A library declaration's nodes are 0.
//
// OpKaPackage: model:Int package:String → exists:Bool n:Uint classID:String*n decls
//
// It returns the model of a package of the class path (ka's
// Model.Package): its top-level classes' class IDs, and its top-level
// functions, properties and type aliases. exists is false, and the rest
// empty, if the class path has no such package.
package kaops

import (
	"context"
	"io"
	"math"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/barteo/kotlin-compiler-go/analysis/ka"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/kcabi"
	"github.com/barteo/kotlin-compiler-go/internal/kcabi/wire"
)

// The operations. The numbers are part of the ABI: append only. 20 to 22
// were the linter operations of package lintops, which OpKaFacts
// replaced; they aren't used again.
const (
	OpKaOpen    kcabi.Op = 10
	OpKaUpdate  kcabi.Op = 11
	OpKaClose   kcabi.Op = 12
	OpKaClass   kcabi.Op = 13
	OpKaPackage kcabi.Op = 14
	OpKaHandles kcabi.Op = 15
	OpKaTrim    kcabi.Op = 16
	OpKaFacts   kcabi.Op = 17
)

// handles are the sessions and models the JVM holds.
var handles kcabi.Handles

// Idle memory. A run's checks leave the heap larger than what stays in
// use, and the collector returns the rest to the system only slowly: a
// host that lives on, as a Gradle daemon, holds it between its builds.
// So once no session has been open for idleDelay, the memory that is
// free goes back to the system.
var idle struct {
	mu       sync.Mutex
	sessions int
	timer    *time.Timer
}

// idleDelay is how long no session is open before the free memory is
// returned: the tasks of a build open sessions one after another.
var idleDelay = 2 * time.Second

// freeMemory returns the free memory to the system.
var freeMemory = debug.FreeOSMemory

// sessionOpened counts a session as open.
func sessionOpened() {
	idle.mu.Lock()
	defer idle.mu.Unlock()
	idle.sessions++
	if idle.timer != nil {
		idle.timer.Stop()
	}
}

// sessionClosed counts a session as closed, and has the free memory
// returned if none is opened within idleDelay.
func sessionClosed() {
	idle.mu.Lock()
	defer idle.mu.Unlock()
	if idle.sessions--; idle.sessions > 0 {
		return
	}
	if idle.timer != nil {
		idle.timer.Stop()
	}
	idle.timer = time.AfterFunc(idleDelay, func() {
		idle.mu.Lock()
		open := idle.sessions > 0
		idle.mu.Unlock()
		if !open {
			freeMemory()
		}
	})
}

func init() {
	kcabi.Register(OpKaOpen, open)
	kcabi.Register(OpKaUpdate, update)
	kcabi.Register(OpKaClose, closeHandle)
	kcabi.Register(OpKaClass, class)
	kcabi.Register(OpKaPackage, pkg)
	kcabi.Register(OpKaHandles, func([]byte) ([]byte, error) {
		var w wire.Writer
		w.Uint(uint64(handles.Len()))
		return w.Message(), nil
	})
	kcabi.Register(OpKaFacts, factsOp)
	kcabi.Register(OpKaTree, treeOp)
	kcabi.Register(OpKaTrim, func([]byte) ([]byte, error) { return nil, ka.Trim() })
}

func pkg(req []byte) ([]byte, error) {
	r := wire.NewReader(req)
	h := kcabi.Handle(r.Int())
	name := r.String()
	if err := r.Err(); err != nil {
		return nil, err
	}
	m, err := kcabi.Get[*ka.Model](&handles, h)
	if err != nil {
		return nil, err
	}
	var w wire.Writer
	p := m.Package(name)
	w.Bool(p != nil)
	if p == nil {
		p = &ka.Package{}
	}
	w.Uint(uint64(len(p.Classes)))
	for _, id := range p.Classes {
		w.String(id)
	}
	writeDecls(&w, p.Decls)
	return w.Message(), nil
}

func class(req []byte) ([]byte, error) {
	r := wire.NewReader(req)
	h := kcabi.Handle(r.Int())
	id := r.String()
	if err := r.Err(); err != nil {
		return nil, err
	}
	m, err := kcabi.Get[*ka.Model](&handles, h)
	if err != nil {
		return nil, err
	}
	var w wire.Writer
	if d := m.Class(id); d != nil {
		writeDecls(&w, []*ka.Decl{d})
	} else {
		writeDecls(&w, nil)
	}
	return w.Message(), nil
}

func open(req []byte) ([]byte, error) {
	r := wire.NewReader(req)
	var cfg ka.Config
	cfg.JDKHome = r.String()
	cfg.NoJDK = r.Bool()
	if classpath.IsRuntimeHome(cfg.JDKHome) {
		// kc run's java.home: the program runs on kc's runtime library,
		// so the analysis takes the JDK's classes from it.
		cfg.JDKHome, cfg.Runtime = "", true
	}
	cfg.ModuleName = r.String()
	cfg.Jobs = int(r.Uint())
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		cfg.ClassPath = append(cfg.ClassPath, r.String())
	}
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		cfg.FriendPaths = append(cfg.FriendPaths, r.String())
	}
	var withFacts bool
	if r.Err() == nil && r.Len() > 0 {
		withFacts = r.Bool()
		for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
			cfg.OptIns = append(cfg.OptIns, r.String())
		}
	}
	// The JVM target, after the opt-ins: a caller that names none
	// checks for 1.8, as kotlinc does.
	if r.Err() == nil && r.Len() > 0 {
		cfg.JVMTarget = r.String()
	}
	// The explicit API mode, after the JVM target: a caller that names
	// none checks with it disabled, as kotlinc does.
	if r.Err() == nil && r.Len() > 0 {
		cfg.ExplicitAPIMode = r.String()
	}
	// The module's multiplatform fragments, after the explicit API mode:
	// each one's name, roots and the names of those it refines
	// (ka.Fragment). A caller that names none checks one platform
	// compilation.
	var fragments []ka.Fragment
	if r.Err() == nil && r.Len() > 0 {
		for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
			f := ka.Fragment{Name: r.String()}
			for k := r.Uint(); k > 0 && r.Err() == nil; k-- {
				f.Roots = append(f.Roots, r.String())
			}
			for k := r.Uint(); k > 0 && r.Err() == nil; k-- {
				f.Refines = append(f.Refines, r.String())
			}
			fragments = append(fragments, f)
		}
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	s := ka.Open(cfg)
	switch {
	case withFacts && len(fragments) > 0:
		s = ka.OpenFragments(cfg, fragments)
	case withFacts:
		s = ka.OpenFacts(cfg)
	}
	var w wire.Writer
	w.Int(int64(handles.Put(s)))
	sessionOpened()
	return w.Message(), nil
}

func update(req []byte) ([]byte, error) {
	r := wire.NewReader(req)
	h := kcabi.Handle(r.Int())
	var sources []ka.Source
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		sources = append(sources, ka.Source{Path: r.String()})
	}
	var kept []uint64
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		kept = append(kept, r.Uint())
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	s, err := kcabi.Get[*ka.Session](&handles, h)
	if err != nil {
		return nil, err
	}
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		return nil, err
	}
	tm := ka.NewTimer()
	defer tm.Print("update")
	defer tm.Mark("encode")
	var w wire.Writer
	w.Int(int64(handles.Put(m)))
	w.Uint(m.Check)
	same := slices.Contains(kept, m.Check)
	w.Bool(same)
	if same {
		return w.Message(), nil
	}
	writeFiles(&w, m)
	return w.Message(), nil
}

// writeFiles writes model m's files and diagnostics.
func writeFiles(w *wire.Writer, m *ka.Model) {
	w.Uint(uint64(len(m.Files)))
	for _, f := range m.Files {
		w.String(f.Path)
		w.String(f.Package)
		writeAnnotations(w, f.Annotations)
		writeDecls(w, f.Decls)
		w.Uint(uint64(len(f.Lookups)))
		for _, l := range f.Lookups {
			w.String(l.Scope)
			w.Uint(uint64(l.Kind))
			w.String(l.Name)
		}
		w.Uint(uint64(f.Snapshot.NodeCount()))
		w.Uint(f.Snapshot.KindSequenceHash())
	}
	w.Uint(uint64(len(m.Diagnostics)))
	for _, d := range m.Diagnostics {
		w.String(d.Path)
		w.Uint(uint64(d.Line))
		w.Uint(uint64(d.Col))
		w.String(d.Message)
		w.String(d.Feature)
	}
}

func writeDecls(w *wire.Writer, ds []*ka.Decl) {
	w.Uint(uint64(len(ds)))
	for _, d := range ds {
		w.Uint(uint64(d.Kind))
		w.String(d.Name)
		w.Uint(uint64(d.Node))
		w.String(d.ClassID)
		w.Uint(uint64(d.Visibility))
		w.Uint(uint64(d.Modality))
		w.Uint(uint64(d.Flags))
		w.Uint(uint64(d.Variance))
		writeType(w, d.Type)
		writeType(w, d.Receiver)
		writeTypes(w, d.Supertypes)
		writeTypes(w, d.Bounds)
		writeAnnotations(w, d.Annotations)
		writeDecls(w, d.TypeParams)
		writeDecls(w, d.Params)
		writeDecls(w, d.Members)
		writeValue(w, d.Default)
		writeDecls(w, d.Locals)
		w.String(d.Module)
		w.Uint(uint64(len(d.Inheritors)))
		for _, c := range d.Inheritors {
			w.String(c)
		}
		writeType(w, d.FieldType)
		writeDecls(w, d.Contexts)
	}
}

func writeTypes(w *wire.Writer, ts []*ka.Type) {
	w.Uint(uint64(len(ts)))
	for _, t := range ts {
		writeType(w, t)
	}
}

func writeType(w *wire.Writer, t *ka.Type) {
	if t == nil {
		w.Uint(0)
		return
	}
	w.Uint(uint64(t.Kind))
	w.String(t.ClassID)
	var flags uint64
	for i, on := range [...]bool{t.Nullable, t.Flexible, t.DefinitelyNonNull, t.Extension, t.Delegated} {
		if on {
			flags |= 1 << i
		}
	}
	w.Uint(flags)
	w.Uint(uint64(t.Param))
	w.String(t.Name)
	w.Uint(uint64(t.Contexts))
	w.Uint(uint64(len(t.Args)))
	for _, a := range t.Args {
		w.Uint(uint64(a.Variance))
		writeType(w, a.Type)
	}
	writeType(w, t.Abbrev)
	writeAnnotations(w, t.Annotations)
}

func writeAnnotations(w *wire.Writer, as []ka.Annotation) {
	w.Uint(uint64(len(as)))
	for i := range as {
		writeAnnotation(w, &as[i])
	}
}

func writeAnnotation(w *wire.Writer, a *ka.Annotation) {
	w.String(a.ClassID)
	w.Uint(uint64(a.Node))
	w.String(a.Target)
	implied := uint64(0)
	if a.Implied {
		implied = 1
	}
	w.Uint(implied)
	w.Uint(uint64(len(a.Args)))
	for _, arg := range a.Args {
		w.String(arg.Name)
		writeValue(w, arg.Value)
	}
	w.Uint(uint64(len(a.TypeArgs)))
	for _, t := range a.TypeArgs {
		writeType(w, t)
	}
	w.String(a.Alias)
}

func writeValue(w *wire.Writer, v *ka.Value) {
	if v == nil {
		w.Uint(0)
		return
	}
	w.Uint(uint64(v.Kind))
	w.Uint(uint64(v.Node))
	switch v.Kind {
	case ka.ValueConst:
		w.Uint(uint64(v.Const))
		switch v.Const {
		case ka.ConstNull:
		case ka.ConstFloat, ka.ConstDouble:
			w.Uint(math.Float64bits(v.Float))
		case ka.ConstString:
			w.String(v.Str)
		default:
			w.Int(v.Bits)
		}
	case ka.ValueEnum:
		w.String(v.ClassID)
		w.String(v.Entry)
	case ka.ValueClass:
		writeType(w, v.Type)
	case ka.ValueAnnotation:
		if v.Annotation == nil {
			writeAnnotation(w, &ka.Annotation{})
		} else {
			writeAnnotation(w, v.Annotation)
		}
	case ka.ValueArray:
		w.Uint(uint64(len(v.Elems)))
		for _, e := range v.Elems {
			writeValue(w, e)
		}
	}
}

func closeHandle(req []byte) ([]byte, error) {
	r := wire.NewReader(req)
	h := kcabi.Handle(r.Int())
	if err := r.Err(); err != nil {
		return nil, err
	}
	x, err := handles.Get(h)
	if err != nil {
		return nil, err
	}
	handles.Delete(h)
	switch m := x.(type) {
	case *ka.Model:
		dropFacts(m)
	case *ka.Session:
		sessionClosed()
	}
	if c, ok := x.(io.Closer); ok {
		return nil, c.Close()
	}
	return nil, nil
}

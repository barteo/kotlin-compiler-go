package driver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/barteo/kotlin-compiler-go/internal/check"
	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/codegen"
	"github.com/barteo/kotlin-compiler-go/internal/ic"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// An incremental compile (Options.ICDir) compiles only the files a change
// affects, into an output directory that holds the last compile's classes,
// and writes the same classes a compile of all the files would.
//
// It keeps a state (internal/ic) of what each file compiled to: its
// classes, what they declare (their ABI), and the names the file looked up.
// A compile reads all the files, and compiles those whose texts changed,
// with the files whose inline functions they call (inlineClosure): each
// compile parses and declares all the files, but checks and generates only
// those (hooks.only). Then the ABIs of the files compiled are compared with
// the state's: the declarations that changed affect the files that looked
// them up, declare them too, or extend their classes (ic.Index.Affected),
// which are compiled next, and so on, until no declaration changes. Each
// compile reads the files as they are now, so the classes of the files
// compiled first are still right after the others.
//
// The classes are kept in memory until the last compile, and only then
// written, with the facades of the multi-file classes and the
// .kotlin_module file, and the state saved, so a compile that fails
// changes nothing. A compile with options or a class path other than the
// last's, or of a module with Java sources or compiler plugins, compiles
// everything, as does one whose output directory isn't as the state says,
// or which more than half of the files would be compiled in.

// icDebug prints what incremental compiles do ($KC_IC_DEBUG).
var icDebug = os.Getenv("KC_IC_DEBUG") != ""

// ICStats says what an incremental compile did, for tests.
type ICStats struct {
	// Whole is why everything was compiled, or "" if it wasn't.
	Whole string
	// Rounds are the files compiled in each round, by path.
	Rounds [][]string
	// Unchanged is set if no file changed, and nothing was compiled.
	Unchanged bool
	// Retries are the rounds compiled again, as they didn't check a file
	// whose inline functions' bodies the files generated copy.
	Retries int
}

// incremental reports why a compile with opts can't be incremental, or "".
func notIncremental(opts Options, javaPaths []string) string {
	switch {
	case len(javaPaths) > 0 || len(opts.JavaSourceRoots) > 0:
		return "java sources"
	case opts.Compose || opts.Metro || opts.Serialization || opts.Parcelize:
		return "compiler plugin"
	case opts.Lost != nil:
		return "lost"
	}
	return ""
}

// optionsKey says what a module is compiled with: its options, its class
// path's files and the compiler, as of now.
func optionsKey(opts Options) string {
	var b strings.Builder
	frontend, _ := frontendOf(opts)
	fmt.Fprintf(&b, "ic=%d frontend=%s module=%q jvm=%q nojvmdefault=%t compat=%t debug=%t optins=%q extra=%t exp=%t nowarn=%t api=%v %v rv=%v mpp=%t hidden=%t javatypes=%t nojdk=%t boxed=%t kotlinpkg=%t features=%q apiversion=%q jsr305=%q jspecify=%v nullability=%q\n",
		ic.Version, frontend, opts.ModuleName, opts.JVMTarget, opts.NoJVMDefault, opts.JVMDefaultCompat, opts.Debug, opts.OptIns,
		opts.ExtraWarnings, opts.ExperimentalWarnings, opts.NoWarn, opts.ExplicitAPI, opts.ExplicitReturnTypes, opts.ReturnValues,
		opts.MultiPlatform, opts.KeepHidden, opts.JavaTypes, opts.NoJDK, opts.JvmExposeBoxed, opts.AllowKotlinPackage,
		opts.Features.Flags(), opts.APIVersion, opts.JSR305.String(), opts.JSpecify, opts.NullabilityAnnotations.String())
	stamp := func(path string) {
		fi, err := os.Stat(path)
		if err != nil {
			fmt.Fprintf(&b, "%q missing\n", path)
			return
		}
		if !fi.IsDir() {
			fmt.Fprintf(&b, "%q %d %d\n", path, fi.Size(), fi.ModTime().UnixNano())
			return
		}
		// A directory of classes: all its files.
		filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if fi, err := d.Info(); err == nil {
				fmt.Fprintf(&b, "%q %d %d\n", p, fi.Size(), fi.ModTime().UnixNano())
			}
			return nil
		})
	}
	if exe, err := os.Executable(); err == nil {
		stamp(exe)
	}
	jdk := opts.JDKHome
	if jdk == "" && !opts.NoJDK {
		jdk, _ = classpath.FindJDK()
	}
	if jdk != "" {
		stamp(filepath.Join(jdk, "lib", "modules"))
	}
	fmt.Fprintf(&b, "cp\n")
	for _, p := range opts.ClassPath {
		stamp(p)
	}
	fmt.Fprintf(&b, "friends %q\n", opts.FriendPaths)
	return b.String()
}

// lookupRecorder records the names each file looks up.
type lookupRecorder struct {
	mu      sync.Mutex
	lookups map[string][]ic.Key
}

func (r *lookupRecorder) Lookup(f *syntax.File, scope string, _ check.LookupKind, name string) {
	r.mu.Lock()
	r.lookups[f.Path] = append(r.lookups[f.Path], ic.Key{Scope: scope, Name: name})
	r.mu.Unlock()
}

// round is what one compile of an incremental compile generated.
type round struct {
	classes   map[string]map[string][]byte // by file path, then class name
	facades   map[string][]byte            // multi-file classes' facades, by name
	files     map[string]*syntax.File      // the files generated, by path
	hasFacade map[string]bool
	lookups   *lookupRecorder
	// inlines are the files whose inline functions each generated file's
	// classes copy, by path.
	inlines  map[string]map[string]bool
	warnings []*syntax.Error
	all      []*syntax.File // the module's files, as parsed
	stdlib   bool
}

// pick chooses the files a round checks and those it generates, of
// those, for the module's files as parsed, or returns nil to check and
// generate all of them.
type pick func(files []*syntax.File, srcs []string) (check, generate map[*syntax.File]bool)

// compileRound compiles the files of paths that pick returns into memory.
func compileRound(paths []string, opts Options, pick pick) (*round, error) {
	r := &round{classes: map[string]map[string][]byte{}, facades: map[string][]byte{}, files: map[string]*syntax.File{},
		hasFacade: map[string]bool{}, lookups: &lookupRecorder{lookups: map[string][]ic.Key{}}, inlines: map[string]map[string]bool{}}
	var mu sync.Mutex
	var all []*syntax.File
	var declFile map[*syntax.FunDecl]string // the file of each inline function, by path
	var generate map[*syntax.File]bool
	h := &hooks{
		lookups: r.lookups,
		emit: func(i int, name string, data []byte) {
			mu.Lock()
			defer mu.Unlock()
			if i < 0 {
				r.facades[name] = data
				return
			}
			path := all[i].Path
			if r.classes[path] == nil {
				r.classes[path] = map[string][]byte{}
			}
			r.classes[path][name] = data
		},
		generated: func(f *syntax.File, hasFacade bool) {
			r.files[f.Path] = f
			r.hasFacade[f.Path] = hasFacade
		},
		checked: func(files []*syntax.File, _ map[*syntax.File]bool) {
			all = files
			declFile = inlineFiles(files)
		},
		inlined: func(from *syntax.File, d *syntax.FunDecl) {
			p, ok := declFile[d]
			if !ok || p == from.Path {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if r.inlines[from.Path] == nil {
				r.inlines[from.Path] = map[string]bool{}
			}
			r.inlines[from.Path][p] = true
		},
		stdlib: func(has bool) { r.stdlib = has },
	}
	if pick != nil {
		h.only = func(files []*syntax.File, srcs []string) map[*syntax.File]bool {
			var check map[*syntax.File]bool
			check, generate = pick(files, srcs)
			return check
		}
		h.generate = func([]*syntax.File, map[*syntax.File]bool) map[*syntax.File]bool { return generate }
	}
	err := compile(paths, opts, &r.warnings, h)
	r.all = all
	var u *codegen.UncheckedInlineError
	if errors.As(err, &u) {
		if p, ok := declFile[u.Decl]; ok {
			return r, &missingInline{p}
		}
	}
	return r, err
}

// missingInline is the error of a round that didn't check the file of an
// inline function whose body a generated file's classes copy.
type missingInline struct{ path string }

func (e *missingInline) Error() string { return e.path + ": an inline function's body wasn't checked" }

// inlineFiles returns the file of each inline function and accessor of
// files, by path.
func inlineFiles(files []*syntax.File) map[*syntax.FunDecl]string {
	m := map[*syntax.FunDecl]string{}
	var decls func(path string, ds []syntax.Decl)
	decls = func(path string, ds []syntax.Decl) {
		for _, d := range ds {
			switch d := d.(type) {
			case *syntax.FunDecl:
				if d.Inline {
					m[d] = path
				}
			case *syntax.PropDecl:
				for _, a := range []*syntax.FunDecl{d.Getter, d.Setter} {
					if a != nil {
						m[a] = path
					}
				}
			case *syntax.ClassDecl:
				decls(path, d.Members)
			}
		}
	}
	for _, f := range files {
		decls(f.Path, f.Decls)
	}
	return m
}

// compileIncremental is compile for Options.ICDir.
func compileIncremental(paths []string, opts Options, warnings *[]*syntax.Error) error {
	stats := opts.ICStats
	if stats == nil {
		stats = &ICStats{}
	}
	*stats = ICStats{}
	dir := opts.ICDir
	var javaPaths []string
	var kotlin []string
	for _, p := range paths {
		if strings.HasSuffix(p, ".java") {
			javaPaths = append(javaPaths, p)
		} else {
			kotlin = append(kotlin, p)
		}
	}
	st, err := ic.Load(dir)
	if err != nil {
		return err
	}
	key := optionsKey(opts)
	whole := func(reason string) error {
		stats.Whole = reason
		return compileWhole(paths, opts, warnings, st, key)
	}
	if reason := notIncremental(opts, javaPaths); reason != "" {
		return whole(reason)
	}
	switch {
	case st == nil:
		return whole("no state")
	case st.Key != key:
		return whole("options")
	}
	if err := st.Check(opts.OutDir); err != nil {
		return whole("outputs: " + err.Error())
	}
	if slices.Contains(opts.ClassPath, opts.OutDir) {
		return whole("output directory on the class path")
	}
	// The files that changed, were added or were deleted.
	hashes := make([]uint64, len(kotlin))
	ioErrs := make([]error, len(kotlin))
	parallel(len(kotlin), opts.Jobs, func(i int) {
		src, err := os.ReadFile(kotlin[i])
		if err != nil {
			ioErrs[i] = err
			return
		}
		hashes[i] = ic.Sum([]byte(psi.SourceText(src)))
	})
	if err := errors.Join(ioErrs...); err != nil {
		return err
	}
	dirty := map[string]bool{}
	current := map[string]bool{}
	for i, p := range kotlin {
		current[p] = true
		if f := st.Files[p]; f == nil || f.Hash != hashes[i] {
			dirty[p] = true
		}
	}
	if len(current) != len(kotlin) {
		return whole("duplicate paths")
	}
	var deleted []string
	for p := range st.Files {
		if !current[p] {
			deleted = append(deleted, p)
		}
	}
	slices.Sort(deleted)
	if len(dirty) == 0 && len(deleted) == 0 {
		stats.Unchanged = true
		for _, p := range kotlin {
			*warnings = append(*warnings, replay(st.Files[p].Warnings)...)
		}
		return nil
	}

	index := ic.NewIndex(st.Files)
	var touched []ic.Key
	var oldClasses []ic.Class
	for _, p := range deleted {
		f := st.Files[p]
		for k := range f.ABI {
			touched = append(touched, k)
		}
		oldClasses = append(oldClasses, f.Classes...)
	}
	newFiles := map[string]*ic.File{}         // the files compiled, as they are now
	classes := map[string]map[string][]byte{} // their classes, by path
	facades := map[string][]byte{}
	newWarnings := map[string][]*syntax.Error{}
	compiled := map[string]bool{}
	for p := range index.Affected(touched, oldClasses) {
		if current[p] {
			dirty[p] = true
		}
	}
	for len(dirty) > 0 {
		if (len(compiled)+len(dirty))*2 > len(kotlin) {
			return whole("most files")
		}
		var set []string
		var r *round
		extra := map[string]bool{} // files found to need checking for their inline functions
		for {
			set = nil
			var err error
			r, err = compileRound(paths, opts, func(files []*syntax.File, srcs []string) (map[*syntax.File]bool, map[*syntax.File]bool) {
				byPath := map[string]*syntax.File{}
				parts := map[string][]*syntax.File{}
				for _, f := range files {
					byPath[f.Path] = f
					if f.Part != "" {
						parts[f.Facade] = append(parts[f.Facade], f)
					}
				}
				generate := map[*syntax.File]bool{}
				for _, f := range files {
					if dirty[f.Path] {
						generate[f] = true
						// The facade of a multi-file class is built from
						// all its parts' classes.
						for _, g := range parts[f.Facade] {
							if f.Part != "" {
								generate[g] = true
							}
						}
					}
				}
				check := map[*syntax.File]bool{}
				var work []string
				for f := range generate {
					check[f] = true
					set = append(set, f.Path)
					work = append(work, f.Path)
				}
				for p := range extra {
					work = append(work, p)
				}
				// The files whose inline functions their classes copied
				// the last time, and those they copy.
				for len(work) > 0 {
					p := work[len(work)-1]
					work = work[:len(work)-1]
					if f := byPath[p]; f != nil {
						check[f] = true
					}
					var deps []string
					if nf := newFiles[p]; nf != nil {
						deps = nf.Inlines
					} else if of := st.Files[p]; of != nil {
						deps = of.Inlines
					}
					for _, d := range deps {
						if f := byPath[d]; f != nil && !check[f] {
							work = append(work, d)
						}
					}
				}
				return check, generate
			})
			var missing *missingInline
			if errors.As(err, &missing) && !extra[missing.path] {
				extra[missing.path] = true
				stats.Retries++
				continue
			}
			if err != nil {
				return err
			}
			break
		}
		if !r.stdlib {
			return whole("no standard library")
		}
		slices.Sort(set)
		stats.Rounds = append(stats.Rounds, set)
		for _, p := range set {
			newWarnings[p] = nil
		}
		for _, e := range r.warnings {
			newWarnings[e.File] = append(newWarnings[e.File], e)
		}
		for name, data := range r.facades {
			facades[name] = data
		}
		touched = touched[:0]
		oldClasses = oldClasses[:0]
		for _, p := range set {
			nf, err := fileState(p, r, hashes[slices.Index(kotlin, p)], newWarnings[p])
			if err != nil {
				return err
			}
			before := newFiles[p] // as an earlier round compiled it
			newFiles[p] = nf
			classes[p] = r.classes[p]
			compiled[p] = true
			var oldABI map[ic.Key]uint64
			if of := before; of != nil {
				oldABI = of.ABI
				oldClasses = append(oldClasses, of.Classes...)
			} else if of := st.Files[p]; of != nil {
				oldABI = of.ABI
				oldClasses = append(oldClasses, of.Classes...)
			}
			touched = append(touched, ic.Diff(oldABI, nf.ABI)...)
			index.Update(p, nf)
		}
		if icDebug {
			fmt.Fprintf(os.Stderr, "ic: round %v touched %v\n", set, touched)
		}
		dirty = map[string]bool{}
		for p := range index.Affected(touched, oldClasses) {
			if current[p] && !compiled[p] {
				dirty[p] = true
			}
		}
	}

	// Commit: the new classes, and what they replace removed.
	next := &ic.State{Key: key, Files: map[string]*ic.File{}, Facades: map[string]*ic.Facade{}}
	for _, p := range kotlin {
		if f := newFiles[p]; f != nil {
			next.Files[p] = f
		} else {
			next.Files[p] = st.Files[p]
		}
	}
	setFacades(next, facades, st)
	var stale []string
	written := map[string]bool{}
	for _, f := range next.Files {
		for _, o := range f.Outputs {
			written[o.Name] = true
		}
	}
	for _, fc := range next.Facades {
		if written[fc.Output.Name] {
			return whole("duplicate class " + fc.Output.Name)
		}
		written[fc.Output.Name] = true
	}
	for p, f := range st.Files {
		if !compiled[p] && current[p] {
			continue
		}
		for _, o := range f.Outputs {
			if !written[o.Name] {
				stale = append(stale, o.Name)
			}
		}
	}
	for name, fc := range st.Facades {
		if next.Facades[name] == nil && !written[fc.Output.Name] {
			stale = append(stale, fc.Output.Name)
		}
	}
	if err := ic.Begin(dir); err != nil {
		return err
	}
	if err := commit(opts, next, kotlin, classes, facades, stale); err != nil {
		return err
	}
	if err := next.Save(dir); err != nil {
		return err
	}
	if err := ic.End(dir); err != nil {
		return err
	}
	for _, p := range kotlin {
		if compiled[p] {
			*warnings = append(*warnings, newWarnings[p]...)
		} else {
			*warnings = append(*warnings, replay(next.Files[p].Warnings)...)
		}
	}
	return nil
}

// fileState returns what file p compiled to in round r.
func fileState(p string, r *round, hash uint64, warnings []*syntax.Error) (*ic.File, error) {
	f := r.files[p]
	nf := &ic.File{Hash: hash, ABI: map[ic.Key]uint64{}}
	if f != nil {
		nf.HasFacade, nf.Class, nf.Facade, nf.Part = r.hasFacade[p], f.Class(), f.Facade, f.Part
	}
	names := make([]string, 0, len(r.classes[p]))
	for name := range r.classes[p] {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		data := r.classes[p][name]
		nf.Outputs = append(nf.Outputs, ic.Output{Name: name, Size: int64(len(data)), Sum: ic.Sum(data)})
		a, err := ic.Summarize(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for k, v := range a.Members {
			nf.ABI[k] += v
		}
		if a.Self != (ic.Key{}) && !a.Local {
			c := ic.Class{Name: joinKey(a.Self), Sealed: sealed(data)}
			for _, s := range a.Supers {
				c.Supers = append(c.Supers, strings.NewReplacer("/", ".", "$", ".").Replace(s))
			}
			nf.Classes = append(nf.Classes, c)
		}
	}
	nf.Lookups = ic.KeepLookups(r.lookups.lookups[p])
	nf.Inlines = sortedKeys(r.inlines[p])
	for _, w := range warnings {
		nf.Warnings = append(nf.Warnings, ic.Diagnostic{File: w.File, Line: w.Pos.Line, Col: w.Pos.Col, Msg: w.Msg, Code: w.Name})
	}
	return nf, nil
}

func joinKey(k ic.Key) string {
	if k.Scope == "" {
		return k.Name
	}
	return k.Scope + "." + k.Name
}

// sealed reports whether a class file is of a sealed class.
func sealed(data []byte) bool {
	info, err := cf.Parse(data)
	if err != nil || info.Kotlin == nil || info.Kotlin.K != kmeta.KindClassFile {
		return false
	}
	c, err := kmeta.ReadClass(info.Kotlin)
	return err == nil && c.Flags.Modality() == kmeta.Sealed
}

// replay returns the warnings a state keeps.
func replay(ds []ic.Diagnostic) []*syntax.Error {
	out := make([]*syntax.Error, len(ds))
	for i, d := range ds {
		out[i] = &syntax.Error{File: d.File, Pos: syntax.Pos{Line: d.Line, Col: d.Col}, Msg: d.Msg, Name: d.Code, Severity: syntax.SevWarning}
	}
	return out
}

// setFacades sets the facades of next's multi-file classes: those built
// in the compile, and the others' of the last state.
func setFacades(next *ic.State, built map[string][]byte, last *ic.State) {
	parts := map[string][]string{}
	for _, p := range sortedKeys(next.Files) {
		if f := next.Files[p]; f.Part != "" {
			parts[f.Facade] = append(parts[f.Facade], p)
		}
	}
	for name, ps := range parts {
		if data, ok := built[name]; ok {
			next.Facades[name] = &ic.Facade{Output: ic.Output{Name: name, Size: int64(len(data)), Sum: ic.Sum(data)}, Parts: ps}
		} else if last != nil && last.Facades[name] != nil {
			next.Facades[name] = &ic.Facade{Output: last.Facades[name].Output, Parts: ps}
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// commit writes the classes of an incremental compile to the output
// directory, removes the stale ones, and writes the .kotlin_module file.
func commit(opts Options, next *ic.State, order []string, classes map[string]map[string][]byte, facades map[string][]byte, stale []string) error {
	for _, name := range stale {
		err := os.Remove(filepath.Join(opts.OutDir, filepath.FromSlash(name)+".class"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	var dirs sync.Map
	mkdir := func(dir string) error {
		if _, ok := dirs.Load(dir); ok {
			return nil
		}
		err := os.MkdirAll(dir, 0o755)
		if err == nil {
			dirs.Store(dir, true)
		}
		return err
	}
	type file struct {
		name string
		data []byte
	}
	var files []file
	for _, p := range sortedKeys(classes) {
		for _, name := range sortedKeys(classes[p]) {
			files = append(files, file{name, classes[p][name]})
		}
	}
	for _, name := range sortedKeys(facades) {
		files = append(files, file{name, facades[name]})
	}
	errs := make([]error, len(files))
	parallel(len(files), max(2, opts.Jobs), func(i int) {
		path, err := classFilePath(opts.OutDir, files[i].name)
		if errs[i] = err; err != nil {
			return
		}
		if errs[i] = mkdir(filepath.Dir(path)); errs[i] == nil {
			errs[i] = os.WriteFile(path, files[i].data, 0o644)
		}
	})
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return writeStateModule(opts, next, order)
}

// writeStateModule writes the .kotlin_module file of the files of st, in
// order, as writeModule does for a compile's files.
func writeStateModule(opts Options, st *ic.State, order []string) error {
	var classes, facades, parts []string
	var has []bool
	for _, p := range order {
		f := st.Files[p]
		classes, facades, parts, has = append(classes, f.Class), append(facades, f.Facade), append(parts, f.Part), append(has, f.HasFacade)
	}
	st.Module = moduleFile(opts)
	return writeModuleOf(opts, classes, facades, parts, has)
}

// compileWhole compiles all the files of an incremental compile, replacing
// the classes the last state lists with theirs, and saves the state, if
// the compile can be incremental next time.
func compileWhole(paths []string, opts Options, warnings *[]*syntax.Error, last *ic.State, key string) error {
	stats := opts.ICStats
	var kotlin, javaPaths []string
	for _, p := range paths {
		if strings.HasSuffix(p, ".java") {
			javaPaths = append(javaPaths, p)
		} else {
			kotlin = append(kotlin, p)
		}
	}
	removeLast := func(keep map[string]bool) error {
		if last == nil {
			return nil
		}
		var names []string
		for _, f := range last.Files {
			for _, o := range f.Outputs {
				names = append(names, o.Name)
			}
		}
		for _, fc := range last.Facades {
			names = append(names, fc.Output.Name)
		}
		for _, name := range names {
			if keep[name] {
				continue
			}
			err := os.Remove(filepath.Join(opts.OutDir, filepath.FromSlash(name)+".class"))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if last.Module != "" && last.Module != moduleFile(opts) {
			// The module's name changed: so does its file's.
			err := os.Remove(filepath.Join(opts.OutDir, filepath.FromSlash(last.Module)))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	if notIncremental(opts, javaPaths) != "" {
		// A compile as without a state, after which there is none.
		if err := ic.Discard(opts.ICDir); err != nil {
			return err
		}
		if err := removeLast(nil); err != nil {
			return err
		}
		return compile(paths, opts, warnings, nil)
	}
	r, err := compileRound(paths, opts, nil)
	*warnings = append(*warnings, r.warnings...)
	if err != nil {
		return err
	}
	if stats != nil {
		stats.Rounds = [][]string{slices.Clone(kotlin)}
	}
	next := &ic.State{Key: key, Files: map[string]*ic.File{}, Facades: map[string]*ic.Facade{}}
	byFile := map[string][]*syntax.Error{}
	for _, e := range r.warnings {
		byFile[e.File] = append(byFile[e.File], e)
	}
	hashes := map[string]uint64{}
	for _, f := range r.all {
		src, err := os.ReadFile(f.Path)
		if err != nil {
			return err
		}
		hashes[f.Path] = ic.Sum([]byte(psi.SourceText(src)))
	}
	for _, p := range kotlin {
		nf, err := fileState(p, r, hashes[p], byFile[p])
		if err != nil {
			return err
		}
		next.Files[p] = nf
	}
	setFacades(next, r.facades, nil)
	keep := map[string]bool{}
	for _, f := range next.Files {
		for _, o := range f.Outputs {
			keep[o.Name] = true
		}
	}
	for name := range r.facades {
		keep[name] = true
	}
	if err := ic.Begin(opts.ICDir); err != nil {
		return err
	}
	if err := removeLast(keep); err != nil {
		return err
	}
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return err
	}
	if err := commit(opts, next, kotlin, r.classes, r.facades, nil); err != nil {
		return err
	}
	if !r.stdlib {
		// Without the standard library, the compile writes the function
		// interfaces itself: the next is whole too.
		if err := ic.Discard(opts.ICDir); err != nil {
			return err
		}
		return ic.End(opts.ICDir)
	}
	if err := next.Save(opts.ICDir); err != nil {
		return err
	}
	return ic.End(opts.ICDir)
}

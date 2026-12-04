// Package ic keeps what an incremental compile needs from the last compile
// of a module: each source file's classes, what they declare (their ABI)
// and the names it looked up, and works out which files a change affects.
package ic

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
)

// A Key names declarations as the checker's lookups do (check.LookupRecorder):
// Scope is a package or a class, dotted (a.b, a.b.Outer.Inner), and Name a
// simple name in it.
type Key struct{ Scope, Name string }

// ClassABI is what a class file declares that other files' classes may
// depend on: by Key, a hash of each declaration of that name, as the class
// file and its Kotlin metadata have it. Private declarations are left out;
// the bodies of inline functions are in (their instructions), as calls in
// other files copy them.
type ClassABI struct {
	Name string // internal name
	// Self is the key of the class itself, with its scope and simple name,
	// whose hash is that of what the class is (its supertypes, modifiers,
	// type parameters, nested classes...): zero for a file facade, a
	// multi-file part, a synthetic class and a local or anonymous one.
	Self Key
	// Members are the hashes of its declarations, Self's included.
	Members map[Key]uint64
	// Supers are the internal names of its superclass and interfaces.
	Supers []string
	// Outer is the internal name of the class a nested class is in, or "".
	Outer string
	// Local is set on a local or anonymous class, which no other file
	// names.
	Local bool
}

// Summarize returns the ABI of a class file.
func Summarize(data []byte) (*ClassABI, error) {
	info, err := classfile.Parse(data)
	if err != nil {
		return nil, err
	}
	details, err := classfile.ParseDetails(data)
	if err != nil {
		return nil, err
	}
	a := &ClassABI{Name: info.Name, Members: map[Key]uint64{}}
	if info.Super != "" {
		a.Supers = append(a.Supers, info.Super)
	}
	a.Supers = append(a.Supers, info.Interfaces...)
	for _, e := range details.InnerClasses {
		if e.Inner == info.Name {
			a.Outer = e.Outer
			a.Local = e.Outer == "" || e.Simple == ""
		}
	}
	s := &summary{a: a, info: info, details: details, data: data, used: map[[2]string]bool{}}
	fields := map[[2]string]*classfile.MemberDetails{}
	for i := range details.Fields {
		f := &details.Fields[i]
		fields[[2]string{f.Name, f.Desc}] = f
	}
	methods := map[[2]string]*classfile.MemberDetails{}
	for i := range details.Methods {
		m := &details.Methods[i]
		methods[[2]string{m.Name, m.Desc}] = m
	}
	s.fields, s.methods = fields, methods
	s.infoFields = map[[2]string]*classfile.Member{}
	for i := range info.Fields {
		f := &info.Fields[i]
		s.infoFields[[2]string{f.Name, f.Desc}] = f
	}
	s.infoMethods = map[[2]string]*classfile.Member{}
	for i := range info.Methods {
		m := &info.Methods[i]
		s.infoMethods[[2]string{m.Name, m.Desc}] = m
	}
	if a.Local {
		return a, nil
	}
	m := info.Kotlin
	switch {
	case m == nil:
		// A class of no Kotlin metadata: all of it, as the class's.
		s.plainClass()
	case m.K == kmeta.KindClassFile:
		err = s.class()
	case m.K == kmeta.KindFileFacade || m.K == kmeta.KindMultiFilePart:
		err = s.pkg()
	case m.K == kmeta.KindMultiFileClass:
		// Delegates to its parts, whose ABIs have its declarations.
	default:
		// A synthetic class: a lambda's, DefaultImpls... Its other members
		// count as its outer class's.
		s.synthetic()
	}
	return a, err
}

type summary struct {
	a           *ClassABI
	info        *classfile.Info
	details     *classfile.Details
	data        []byte
	fields      map[[2]string]*classfile.MemberDetails
	methods     map[[2]string]*classfile.MemberDetails
	infoFields  map[[2]string]*classfile.Member
	infoMethods map[[2]string]*classfile.Member
	used        map[[2]string]bool // the members a declaration accounts for
	code        map[[2]string]*classfile.Method
}

func (s *summary) add(k Key, v uint64) {
	// Overloads, and declarations of a name in a class and its companion,
	// share a key: their hashes are combined, independent of order.
	s.a.Members[k] += v*0x9e3779b97f4a7c15 + 1
}

// member hashes a JVM member, if the class has it, and marks it used.
func (s *summary) member(h *hasher, sig *kmeta.JVMSig, field bool) {
	if sig == nil {
		h.str("-")
		return
	}
	k := [2]string{sig.Name, sig.Desc}
	s.used[k] = true
	h.str(sig.Name)
	h.str(sig.Desc)
	if field {
		h.value(s.infoFields[k])
		h.value(s.fields[k])
	} else {
		h.value(s.infoMethods[k])
		h.value(s.methods[k])
	}
}

// body hashes the instructions of a method, without its line numbers.
func (s *summary) body(h *hasher, name, desc string) {
	if s.code == nil {
		s.code = map[[2]string]*classfile.Method{}
		if ms, err := classfile.ReadMethods(s.data); err == nil {
			for _, m := range ms {
				s.code[[2]string{m.Name, m.Desc}] = m
			}
		}
	}
	m := s.code[[2]string{name, desc}]
	if m == nil {
		h.str("-")
		return
	}
	s.used[[2]string{name, desc}] = true
	insns, err := m.Decode()
	if err != nil {
		h.bytes(m.Code)
		return
	}
	for i := range insns {
		insns[i].Off = 0
	}
	h.value(insns)
	h.value(m.Handlers)
}

// inlineBodies hashes the bodies of the methods of an inline function:
// itself, its $default and its $$forInline.
func (s *summary) inlineBodies(h *hasher, sig kmeta.JVMSig) {
	s.body(h, sig.Name, sig.Desc)
	s.body(h, sig.Name+"$$forInline", sig.Desc)
	for _, m := range s.info.Methods {
		if m.Name == sig.Name+"$default" {
			s.body(h, m.Name, m.Desc)
			s.used[[2]string{m.Name, m.Desc}] = true
		}
	}
}

// defaults marks used the $default methods of a function and hashes them.
func (s *summary) defaults(h *hasher, name string) {
	for _, m := range s.info.Methods {
		if m.Name == name+"$default" {
			s.member(h, &kmeta.JVMSig{Name: m.Name, Desc: m.Desc}, false)
		}
	}
}

func private(f kmeta.Flags) bool {
	v := f.Visibility()
	return v == kmeta.Private || v == kmeta.PrivateToThis || v == kmeta.Local
}

func inlineFun(f *kmeta.Function) bool  { return f.Flags>>10&1 != 0 }
func inlineAccessor(f kmeta.Flags) bool { return f>>9&1 != 0 }

func (s *summary) function(scope string, f *kmeta.Function, extra ...string) {
	if private(f.Flags) {
		s.markPrivate(&f.JVM)
		return
	}
	h := newHasher()
	h.value(f)
	s.member(h, &f.JVM, false)
	s.defaults(h, f.JVM.Name)
	if inlineFun(f) {
		s.inlineBodies(h, f.JVM)
	}
	sum := h.sum()
	s.add(Key{scope, f.Name}, sum)
	for _, sc := range extra {
		s.add(Key{sc, f.Name}, sum)
	}
}

func (s *summary) property(scope string, p *kmeta.Property, extra ...string) {
	if private(p.Flags) {
		s.markPrivate(p.Getter, p.Setter, p.Field, p.Synthetic)
		return
	}
	h := newHasher()
	h.value(p)
	s.member(h, p.Getter, false)
	s.member(h, p.Setter, false)
	s.member(h, p.Field, true)
	s.member(h, p.Synthetic, false)
	if p.Getter != nil && inlineAccessor(p.GetterFlags) {
		s.inlineBodies(h, *p.Getter)
	}
	if p.Setter != nil && inlineAccessor(p.SetterFlags) {
		s.inlineBodies(h, *p.Setter)
	}
	if p.Field == nil {
		// A const or @JvmField property's field may not be in the
		// metadata: a field of its name.
		for _, f := range s.info.Fields {
			if f.Name == p.Name {
				s.member(h, &kmeta.JVMSig{Name: f.Name, Desc: f.Desc}, true)
			}
		}
	}
	sum := h.sum()
	s.add(Key{scope, p.Name}, sum)
	for _, sc := range extra {
		s.add(Key{sc, p.Name}, sum)
	}
}

// markPrivate marks a private declaration's members used, so they aren't
// counted as the class's.
func (s *summary) markPrivate(sigs ...*kmeta.JVMSig) {
	for _, sig := range sigs {
		if sig != nil {
			s.used[[2]string{sig.Name, sig.Desc}] = true
		}
	}
}

// rest hashes the members no declaration accounted for that aren't
// private: bridges, accessors for inline copies, synthetic methods.
func (s *summary) rest(h *hasher) {
	for _, f := range s.info.Fields {
		if f.Access&classfile.AccPrivate == 0 && !s.used[[2]string{f.Name, f.Desc}] {
			h.value(f)
			h.value(s.fields[[2]string{f.Name, f.Desc}])
		}
	}
	for _, m := range s.info.Methods {
		if m.Access&classfile.AccPrivate == 0 && !s.used[[2]string{m.Name, m.Desc}] {
			h.value(m)
			h.value(s.methods[[2]string{m.Name, m.Desc}])
		}
	}
}

// classHeader hashes what the class file says of the class itself.
func (s *summary) classHeader(h *hasher) {
	i := s.info
	h.uint(uint64(i.Access))
	h.str(i.Name)
	h.str(i.Super)
	h.value(i.Interfaces)
	h.str(i.Sig)
	h.value(i.Inner)
	for _, a := range s.details.Annotations {
		// Its metadata is hashed by declaration.
		if a.Type != "Lkotlin/Metadata;" {
			h.value(a)
		}
	}
	h.value(s.details.TypeAnnotations)
	// Its own entries: as a nested class, and its nested classes'. The
	// others are of the classes its code names.
	for _, e := range s.details.InnerClasses {
		if e.Inner == i.Name || e.Outer == i.Name {
			h.value(e)
		}
	}
	h.str(i.Retention)
	h.value(i.KotlinTargets)
	h.value(i.JavaTargets)
}

// dotted returns a class id or internal name as a dotted name.
func dotted(name string) string {
	return strings.NewReplacer("/", ".", "$", ".").Replace(name)
}

// split returns the scope and simple name of a dotted name.
func split(fq string) Key {
	if i := strings.LastIndexByte(fq, '.'); i >= 0 {
		return Key{fq[:i], fq[i+1:]}
	}
	return Key{"", fq}
}

func (s *summary) class() error {
	c, err := kmeta.ReadClass(s.info.Kotlin)
	if err != nil {
		return err
	}
	fq := strings.ReplaceAll(c.Name, "/", ".")
	s.a.Self = split(fq)
	// A companion's members are found in its outer class's scope too.
	var extra []string
	if c.Kind() == kmeta.KindCompanion {
		extra = append(extra, s.a.Self.Scope)
	}
	for _, f := range c.Funcs {
		s.function(fq, f, extra...)
	}
	for _, p := range c.Props {
		s.property(fq, p, extra...)
	}
	for _, ctor := range c.Ctors {
		if private(ctor.Flags) {
			s.markPrivate(&ctor.JVM)
			continue
		}
		h := newHasher()
		h.value(ctor)
		s.member(h, &ctor.JVM, false)
		s.defaults(h, "<init>")
		s.add(Key{fq, "<init>"}, h.sum())
	}
	for _, a := range c.Aliases {
		if !private(a.Flags) {
			h := newHasher()
			h.value(a)
			s.add(Key{fq, a.Name}, h.sum())
		}
	}
	h := newHasher()
	s.classHeader(h)
	// What the class is, without its members.
	members := *c
	members.Funcs, members.Props, members.Ctors, members.Aliases, members.Locals = nil, nil, nil, nil, nil
	h.value(members)
	s.add(s.a.Self, h.sum())
	// Its other members, as bridges and accessors for inline functions'
	// copies, count as one member.
	h = newHasher()
	s.rest(h)
	s.add(Key{fq, "<rest>"}, h.sum())
	for _, n := range c.Nested {
		// A nested class's own ABI has its hash; this says it is there.
		s.add(Key{fq, n}, 1)
	}
	for _, e := range c.EnumEntries {
		s.add(Key{fq, e}, 1)
	}
	return nil
}

func (s *summary) pkg() error {
	p, err := kmeta.ReadPackage(s.info.Kotlin)
	if err != nil {
		return err
	}
	pkg := ""
	if i := strings.LastIndexByte(s.info.Name, '/'); i >= 0 {
		pkg = strings.ReplaceAll(s.info.Name[:i], "/", ".")
	}
	if s.info.Kotlin.PN != "" {
		pkg = strings.ReplaceAll(s.info.Kotlin.PN, "/", ".")
	}
	funcs, props, aliases := p.Names()
	for _, n := range funcs {
		fs, err := p.Functions(n)
		if err != nil {
			return err
		}
		for _, f := range fs {
			s.function(pkg, f)
		}
	}
	for _, n := range props {
		ps, err := p.Properties(n)
		if err != nil {
			return err
		}
		for _, pr := range ps {
			s.property(pkg, pr)
		}
	}
	for _, n := range aliases {
		as, err := p.TypeAliases(n)
		if err != nil {
			return err
		}
		for _, a := range as {
			if !private(a.Flags) {
				h := newHasher()
				h.value(a)
				s.add(Key{pkg, a.Name}, h.sum())
			}
		}
	}
	// The facade's other members, as accessors that inline functions'
	// copies call, count as the facade's: by its class name.
	h := newHasher()
	s.classHeader(h)
	h.str(s.info.Kotlin.XS)
	s.rest(h)
	s.add(Key{pkg, "<facade:" + s.info.Name + ">"}, h.sum())
	return nil
}

// plainClass is the ABI of a class without Kotlin metadata.
func (s *summary) plainClass() {
	s.a.Self = split(dotted(s.a.Name))
	h := newHasher()
	s.classHeader(h)
	s.rest(h)
	s.add(s.a.Self, h.sum())
}

// synthetic is the ABI of a synthetic class, as DefaultImpls: its members
// that aren't private, as a declaration of its outer class.
func (s *summary) synthetic() {
	h := newHasher()
	s.classHeader(h)
	s.rest(h)
	if s.a.Outer != "" {
		// In its outer class's scope: a change is one of the outer
		// class's members, which its subclasses' files see.
		s.add(Key{dotted(s.a.Outer), "<synthetic:" + s.a.Name + ">"}, h.sum())
	} else {
		s.add(split(dotted(s.a.Name)), h.sum())
	}
}

package classfile

import "encoding/binary"

// Reflect holds what run-time reflection needs of a class file beyond
// Info: the annotations visible at run time with their values, methods'
// thrown exceptions, parameter names and annotation defaults, and the
// EnclosingMethod attribute.
type Reflect struct {
	Annots  []Annotation
	Fields  map[string]*ReflectMember // by name
	Methods map[string]*ReflectMember // by name and descriptor
	// EnclosingClass, EnclosingName and EnclosingDesc are a local or
	// anonymous class's EnclosingMethod: its class, and its method's name
	// and descriptor, or "" if it isn't in a method.
	EnclosingClass, EnclosingName, EnclosingDesc string
	// Record is a record's components, from its Record attribute, or
	// nil.
	Record []RecordComponent
}

// RecordComponent is a record component: its name, descriptor, generic
// signature or "", and annotations.
type RecordComponent struct {
	Name, Desc, Sig string
	Annots          []Annotation
}

// ReflectMember is what Reflect has of a field or method.
type ReflectMember struct {
	Annots      []Annotation
	Params      [][]Annotation // by the descriptor's parameters
	Exceptions  []string       // internal names
	ParamNames  []string       // from MethodParameters, or nil
	ParamAccess []uint16
	Default     *ElementValue // an annotation element's default
}

// ParseReflect reads the reflection details of a class file.
func ParseReflect(data []byte) (*Reflect, error) {
	r := &reader{b: data}
	p, err := readPool(r)
	if err != nil {
		return nil, err
	}
	rf := &Reflect{Fields: map[string]*ReflectMember{}, Methods: map[string]*ReflectMember{}}
	r.skip(6) // access, this, super
	r.skip(2 * int(r.u2()))
	annots := func(size int) []Annotation {
		end := r.pos + size
		as := readAnnotations(r, p)
		r.pos = min(end, len(r.b))
		return as
	}
	params := func(size int) [][]Annotation {
		end := r.pos + size
		n := int(r.u1())
		out := make([][]Annotation, n)
		for i := range n {
			out[i] = readAnnotations(r, p)
			if r.err != nil {
				break
			}
		}
		r.pos = min(end, len(r.b))
		return out
	}
	for kind := range 2 {
		for range r.u2() {
			r.skip(2)
			name, _ := p.utf8(r.u2())
			desc, _ := p.utf8(r.u2())
			m := &ReflectMember{}
			for range r.u2() {
				attr, _ := p.utf8(r.u2())
				size := int(r.u4())
				end := r.pos + size
				switch attr {
				case "RuntimeVisibleAnnotations":
					m.Annots = annots(size)
				case "RuntimeVisibleParameterAnnotations":
					m.Params = params(size)
				case "Exceptions":
					for range r.u2() {
						if c, err := p.class(r.u2()); err == nil {
							m.Exceptions = append(m.Exceptions, c)
						}
					}
				case "MethodParameters":
					for range r.u1() {
						n, i := "", r.u2()
						if i != 0 {
							n, _ = p.utf8(i)
						}
						m.ParamNames = append(m.ParamNames, n)
						m.ParamAccess = append(m.ParamAccess, r.u2())
					}
				case "AnnotationDefault":
					if v, ok := readValue(r, p, 1); ok {
						m.Default = &v
					}
				}
				r.pos = min(end, len(r.b))
			}
			if kind == 0 {
				rf.Fields[name] = m
			} else {
				rf.Methods[name+desc] = m
			}
		}
	}
	for range r.u2() {
		attr, _ := p.utf8(r.u2())
		size := int(r.u4())
		end := r.pos + size
		switch attr {
		case "RuntimeVisibleAnnotations":
			rf.Annots = annots(size)
		case "Record":
			rf.Record = []RecordComponent{}
			for range r.u2() {
				var rc RecordComponent
				rc.Name, _ = p.utf8(r.u2())
				rc.Desc, _ = p.utf8(r.u2())
				for range r.u2() {
					attr, _ := p.utf8(r.u2())
					size := int(r.u4())
					end := r.pos + size
					switch attr {
					case "Signature":
						rc.Sig, _ = p.utf8(r.u2())
					case "RuntimeVisibleAnnotations":
						rc.Annots = annots(size)
					}
					r.pos = min(end, len(r.b))
				}
				rf.Record = append(rf.Record, rc)
			}
		case "EnclosingMethod":
			rf.EnclosingClass, _ = p.class(r.u2())
			if nt := r.u2(); nt != 0 && int(nt) < len(p.tags) && p.tags[nt] == tagNameAndType {
				off := p.offs[nt]
				rf.EnclosingName, _ = p.utf8(binary.BigEndian.Uint16(p.b[off:]))
				rf.EnclosingDesc, _ = p.utf8(binary.BigEndian.Uint16(p.b[off+2:]))
			}
		}
		r.pos = min(end, len(r.b))
	}
	if r.err != nil {
		return nil, r.err
	}
	return rf, nil
}

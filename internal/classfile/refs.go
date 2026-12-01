package classfile

import "encoding/binary"

// Ref is a class or a member a class file's constant pool refers to.
type Ref struct {
	// Kind is 'C' for a class, 'F' for a field and 'M' for a method.
	Kind byte
	// Owner is the class's internal name, or the member's class's.
	Owner string
	// Name and Desc are the member's, for a field or a method.
	Name, Desc string
}

// Refs returns the name of the class a class file declares and the
// classes, fields and methods its constant pool refers to, in pool order.
// An array class's entry is left out, as are the classes array types
// name.
func Refs(data []byte) (string, []Ref, error) {
	r := &reader{b: data}
	p, err := readPool(r)
	if err != nil {
		return "", nil, err
	}
	r.skip(2) // access
	self, err := p.class(r.u2())
	if err != nil {
		return "", nil, err
	}
	u2 := func(off int) uint16 { return binary.BigEndian.Uint16(p.b[off:]) }
	var refs []Ref
	for i, tag := range p.tags {
		switch tag {
		case tagClass:
			name, err := p.class(uint16(i))
			if err != nil {
				return "", nil, err
			}
			if name != "" && name[0] != '[' {
				refs = append(refs, Ref{Kind: 'C', Owner: name})
			}
		case tagFieldref, tagMethodref, tagInterfaceMethodref:
			off := p.offs[i]
			owner, err := p.class(u2(off))
			if err != nil {
				return "", nil, err
			}
			nt := u2(off + 2)
			if int(nt) >= len(p.tags) || p.tags[nt] != tagNameAndType {
				continue
			}
			name, err := p.utf8(u2(p.offs[nt]))
			if err != nil {
				return "", nil, err
			}
			desc, err := p.utf8(u2(p.offs[nt] + 2))
			if err != nil {
				return "", nil, err
			}
			kind := byte('M')
			if tag == tagFieldref {
				kind = 'F'
			}
			refs = append(refs, Ref{Kind: kind, Owner: owner, Name: name, Desc: desc})
		}
	}
	return self, refs, nil
}

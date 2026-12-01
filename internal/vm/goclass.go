package vm

import (
	"sync"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// goClassDef describes a class implemented entirely in Go, which has no
// class file: the runtime library's private classes, such as iterators,
// collection views and immutable collections.
type goClassDef struct {
	name    string
	super   string // the superclass: java/lang/Object if ""
	ifaces  []string
	methods map[string]Native // by name+descriptor
	access  uint16
}

var (
	goClassMu   sync.Mutex
	goClassDefs = map[string]*goClassDef{}
)

// defGoClass registers a Go class; the VM defines it when first asked.
func defGoClass(name, super string, ifaces []string, methods ...any) {
	d := &goClassDef{name: name, super: super, ifaces: ifaces, methods: map[string]Native{}, access: cf.AccPublic | cf.AccFinal | cf.AccSuper}
	for i := 0; i < len(methods); i += 2 {
		d.methods[methods[i].(string)] = methods[i+1].(Native)
	}
	goClassMu.Lock()
	goClassDefs[name] = d
	goClassMu.Unlock()
}

// goClass returns a Go class of this VM, defining it the first time.
func (vm *VM) goClass(name string) *Class {
	c, err := vm.Load(name)
	if err != nil {
		panic("kc run: no Go class " + name + ": " + err.Error())
	}
	return c
}

// defineGo defines a Go class, or returns nil if name isn't one.
func (vm *VM) defineGo(name string) (*Class, error) {
	goClassMu.Lock()
	d := goClassDefs[name]
	goClassMu.Unlock()
	if d == nil {
		return nil, nil
	}
	super := d.super
	if super == "" {
		super = "java/lang/Object"
	}
	sc, err := vm.Load(super)
	if err != nil {
		return nil, err
	}
	c := &Class{vm: vm, Name: name, Access: d.access, Super: sc, methods: map[string]*Method{}, nslots: sc.nslots}
	c.initCond = sync.NewCond(&c.initMu)
	c.state = stateInitialized
	for _, i := range d.ifaces {
		ic, err := vm.Load(i)
		if err != nil {
			return nil, err
		}
		c.Interfaces = append(c.Interfaces, ic)
	}
	for key, n := range d.methods {
		i := 0
		for key[i] != '(' {
			i++
		}
		m := &Method{Class: c, Name: key[:i], Desc: key[i:], Access: cf.AccPublic}
		m.slots, m.ret = argSlots(m.Desc)
		m.slots++
		m.native = adapt(m, n)
		m.once.Do(func() {})
		c.methods[key] = m
	}
	return c, nil
}

// newGo returns a new object of a Go class with a payload.
func (vm *VM) newGo(class string, payload any) *Object {
	c := vm.goClass(class)
	return &Object{class: c, fields: make([]Value, c.nslots), native: payload}
}

package check

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Qualifiers of K2's predefined enhancements of JDK members
// (predefinedEnhancementInfo.kt), which kotlinc applies whatever the
// JDK's annotations.
type jdkQual uint8

const (
	jdkKeep        jdkQual = iota // as read: a platform type
	jdkNullable                   // T?
	jdkNotPlatform                // T: its nullability is the substitution's
	jdkNotNullable                // T & Any
)

// jdkMember is a member's enhancement: the qualifiers of its return
// type and of each parameter's type, each in preorder, the type first
// and then its arguments.
type jdkMember struct {
	ret    []jdkQual
	params [][]jdkQual
}

var (
	qNP  = []jdkQual{jdkNotPlatform}
	qNPN = []jdkQual{jdkNotPlatform, jdkNotNullable}
	qN   = []jdkQual{jdkNullable}
	qNN  = []jdkQual{jdkNotNullable}
	qNP2 = []jdkQual{jdkNotPlatform, jdkNotPlatform}
	qNP3 = []jdkQual{jdkNotPlatform, jdkNotPlatform, jdkNotPlatform}
	qNP4 = []jdkQual{jdkNotPlatform, jdkNotPlatform, jdkNotPlatform, jdkNotPlatform}
)

// jdkEnhancements are K2's predefined enhancements of JDK members, by
// class, name and parameter count, which tell its entries apart. Those
// that K2 reports as errors only from a language version on, List's
// addFirst() and the others, are errors here.
var jdkEnhancements = map[string]map[string]map[int]jdkMember{
	"java/util/Iterator": {
		"forEachRemaining": {1: {params: [][]jdkQual{qNP2}}},
	},
	"java/lang/Iterable": {
		"spliterator": {0: {ret: qNP2}},
	},
	"java/util/Collection": {
		"removeIf":       {1: {params: [][]jdkQual{qNP2}}},
		"stream":         {0: {ret: qNP2}},
		"parallelStream": {0: {ret: qNP2}},
	},
	"java/util/List": {
		"replaceAll":  {1: {params: [][]jdkQual{qNP2}}},
		"addFirst":    {1: {params: [][]jdkQual{qNP}}},
		"addLast":     {1: {params: [][]jdkQual{qNP}}},
		"removeFirst": {0: {ret: qNP}},
		"removeLast":  {0: {ret: qNP}},
	},
	"java/util/LinkedList": {
		"addFirst":    {1: {params: [][]jdkQual{qNP}}},
		"addLast":     {1: {params: [][]jdkQual{qNP}}},
		"removeFirst": {0: {ret: qNP}},
		"removeLast":  {0: {ret: qNP}},
	},
	"java/util/LinkedHashSet": {
		"addFirst":    {1: {params: [][]jdkQual{qNP}}},
		"addLast":     {1: {params: [][]jdkQual{qNP}}},
		"removeFirst": {0: {ret: qNP}},
		"removeLast":  {0: {ret: qNP}},
		"getFirst":    {0: {ret: qNP}},
		"getLast":     {0: {ret: qNP}},
	},
	"java/util/Map": {
		"forEach":     {1: {params: [][]jdkQual{qNP3}}},
		"putIfAbsent": {2: {ret: qN, params: [][]jdkQual{qNP, qNP}}},
		"replace": {
			2: {ret: qN, params: [][]jdkQual{qNP, qNP}},
			3: {params: [][]jdkQual{qNP, qNP, qNP}},
		},
		"replaceAll":       {1: {params: [][]jdkQual{qNP4}}},
		"compute":          {2: {ret: qN, params: [][]jdkQual{qNP, {jdkNotPlatform, jdkNotPlatform, jdkNullable, jdkNullable}}}},
		"computeIfAbsent":  {2: {ret: qNP, params: [][]jdkQual{qNP, qNP3}}},
		"computeIfPresent": {2: {ret: qN, params: [][]jdkQual{qNP, {jdkNotPlatform, jdkNotPlatform, jdkNotNullable, jdkNullable}}}},
		"merge":            {3: {ret: qN, params: [][]jdkQual{qNP, qNN, {jdkNotPlatform, jdkNotNullable, jdkNotNullable, jdkNullable}}}},
	},
	"java/util/LinkedHashMap": {
		"putFirst": {2: {ret: qN, params: [][]jdkQual{qNP, qNP}}},
		"putLast":  {2: {ret: qN, params: [][]jdkQual{qNP, qNP}}},
	},
	"java/util/Optional": {
		"empty":      {0: {ret: qNPN}},
		"of":         {1: {ret: qNPN, params: [][]jdkQual{qNN}}},
		"ofNullable": {1: {ret: qNPN, params: [][]jdkQual{qN}}},
		"get":        {0: {ret: qNN}},
		"ifPresent":  {1: {params: [][]jdkQual{qNPN}}},
	},
	"java/lang/ref/Reference": {
		"get": {0: {ret: qN}},
	},
	// Not an enhancement: Throwable is kotlin.Throwable, whose message
	// and cause are String? and Throwable?, not platform types.
	"java/lang/Throwable": {
		"getMessage": {0: {ret: qN}},
		"getCause":   {0: {ret: qN}},
	},
	"java/util/function/Predicate":   {"test": {1: {params: [][]jdkQual{qNP}}}},
	"java/util/function/BiPredicate": {"test": {2: {params: [][]jdkQual{qNP, qNP}}}},
	"java/util/function/Consumer":    {"accept": {1: {params: [][]jdkQual{qNP}}}},
	"java/util/function/BiConsumer":  {"accept": {2: {params: [][]jdkQual{qNP, qNP}}}},
	"java/util/function/Function":    {"apply": {1: {ret: qNP, params: [][]jdkQual{qNP}}}},
	"java/util/function/BiFunction":  {"apply": {2: {ret: qNP, params: [][]jdkQual{qNP, qNP}}}},
	"java/util/function/Supplier":    {"get": {0: {ret: qNP}}},
}

// enhanceJDK applies the predefined enhancement of f, a member of the
// class named cls, if it has one.
func enhanceJDK(cls string, f *types.FunSym) {
	e, ok := jdkEnhancements[cls][f.Name][len(f.Params)]
	if !ok {
		return
	}
	if e.ret != nil {
		f.Ret, _ = applyJDKQuals(f.Ret, e.ret)
	}
	for i, q := range e.params {
		if q != nil {
			p := *f.Params[i]
			p.Type, _ = applyJDKQuals(p.Type, q)
			f.Params[i] = &p
		}
	}
}

// applyJDKQuals applies qs, in preorder, to t and its arguments, and
// returns the qualifiers left over.
func applyJDKQuals(t types.Type, qs []jdkQual) (types.Type, []jdkQual) {
	if len(qs) == 0 {
		return t, qs
	}
	switch q := qs[0]; {
	case q == jdkNullable:
		t = t.Nullable()
	case q == jdkNotPlatform && t.P:
		t.N, t.P = false, false
	case q == jdkNotNullable:
		t = t.NonNull()
		if t.IsParam() {
			t.D = true
		}
	}
	qs = qs[1:]
	if t.K != types.Class || t.A == nil || len(qs) == 0 {
		return t, qs
	}
	args := append([]types.Arg(nil), t.A.List...)
	for i := range args {
		if args[i].V == types.Star {
			qs = qs[1:]
			if len(qs) == 0 {
				break
			}
			continue
		}
		args[i].T, qs = applyJDKQuals(args[i].T, qs)
		if len(qs) == 0 {
			break
		}
	}
	t.A = types.MakeArgs(args)
	return t, qs
}

// Kotlin's collection classes, which Java's are mapped to, by the kind
// of their members' mapped signatures.
var kotlinCollectionKinds = map[string]byte{
	"kotlin/collections/Collection": 'c', "kotlin/collections/MutableCollection": 'c',
	"kotlin/collections/List": 'l', "kotlin/collections/MutableList": 'l',
	"kotlin/collections/Set": 'c', "kotlin/collections/MutableSet": 'c',
	"kotlin/collections/Map": 'm', "kotlin/collections/MutableMap": 'm',
	"java/util/Collection": 'c', "java/util/List": 'l', "java/util/Set": 'c', "java/util/Map": 'm',
}

// collectionArgs returns the instances of Kotlin's collection classes
// that Java class cls, being loaded, is a subclass of, in terms of its
// own type parameters.
func collectionArgs(cls *types.ClassSym) map[byte]types.Type {
	out := map[byte]types.Type{}
	seen := map[*types.ClassSym]bool{}
	queue := []types.Type{cls.This()}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		if t.K != types.Class || seen[t.C] {
			continue
		}
		seen[t.C] = true
		if k, ok := kotlinCollectionKinds[t.C.Name]; ok {
			if _, dup := out[k]; !dup && t.A != nil {
				out[k] = t
				if k == 'l' {
					out['c'] = t
				}
			}
			continue
		}
		if t.C != cls {
			t.C.Ensure() // not cls, whose members are being loaded
		}
		supers := t.C.Supers
		if supers == nil {
			if t.C.Super != nil {
				supers = append(supers, types.ClassType(t.C.Super))
			}
			for _, i := range t.C.Interfaces {
				supers = append(supers, types.ClassType(i))
			}
		}
		s := classSubst(t)
		if t.C == cls {
			// cls's arguments are its own parameters, so its supertypes
			// stand as written. Substituting would ask for the variance
			// of cls's parameters where a supertype's argument is cls's
			// own type (Node<T> implements Comparable<Node<T>>), which
			// loads cls and never returns.
			s = nil
		}
		for _, st := range supers {
			if s != nil {
				st = s.Apply(st)
			}
			queue = append(queue, st)
		}
	}
	return out
}

// mapCollectionMembers gives the members of Java class cls that Kotlin
// collections declare their Kotlin signatures, as K2's JvmMappedScope
// does: ArrayList<String>'s contains(Object) is a contains(String!), and
// HashMap<String, Int>'s get(Object) a get(String!). Unless cls purely
// implements a Kotlin collection (pure), the collection's type arguments
// are those of a Java supertype, platform types: a Map<Integer, Double>'s
// containsKey takes an Int!, and null. A member that cls also declares
// with the Kotlin signature's parameters, as contains(String) beside
// contains(Object) in a Collection<String>, is the one Kotlin calls: the
// mapped one is hidden.
func mapCollectionMembers(cls *types.ClassSym, pure bool) {
	if _, kind := kotlinCollectionKinds[cls.Name]; kotlinMapped[cls.Name] || !kind && len(cls.Supers) == 0 {
		return
	}
	need := false
	for _, n := range []string{"contains", "containsAll", "remove", "removeAll", "retainAll", "indexOf", "lastIndexOf", "containsKey", "containsValue", "get", "getOrDefault"} {
		if len(cls.Methods[n]) > 0 {
			need = true
			break
		}
	}
	if !need {
		return
	}
	cs := collectionArgs(cls)
	arg := func(k byte, i int) (types.Type, bool) {
		t, ok := cs[k]
		if !ok || t.A.Len() <= i || t.A.Get(i).V != types.Inv {
			return types.Type{}, false
		}
		if a := t.A.Get(i).T; !pure && !a.P && a.K != types.Unit {
			a.N, a.P, a.D = true, true, false // Integer's Int! too
			return a, true
		}
		return t.A.Get(i).T, true
	}
	// declared reports whether cls declares another method name than the
	// one of descriptor desc whose parameters are ps.
	declared := func(name, desc string, ps []types.Type) bool {
		return slices.ContainsFunc(cls.Methods[name], func(f *types.FunSym) bool {
			if f.Desc == desc || len(f.Params) != len(ps) {
				return false
			}
			for j, p := range f.Params {
				// Not a primitive's: containsKey(int) beside a
				// Map<Integer, V>'s containsKey(Object) is an overload.
				if p.Type.IsPrimitive() || p.Type.NonNull().String() != ps[j].NonNull().String() {
					return false
				}
			}
			return true
		})
	}
	retype := func(name, desc string, ps ...types.Type) {
		hide := declared(name, desc, ps)
		for i, f := range cls.Methods[name] {
			if f.Desc != desc || len(f.Params) != len(ps) {
				continue
			}
			g := *f
			g.Hidden = g.Hidden || hide
			g.Params = make([]*types.VarSym, len(f.Params))
			for j, p := range f.Params {
				q := *p
				q.Type = ps[j]
				g.Params[j] = &q
			}
			cls.Methods[name][i] = &g
		}
	}
	if e, ok := arg('c', 0); ok {
		retype("contains", "(Ljava/lang/Object;)Z", e)
		retype("remove", "(Ljava/lang/Object;)Z", e)
		for _, n := range []string{"containsAll", "removeAll", "retainAll"} {
			for _, f := range cls.Methods[n] {
				if f.Desc == "(Ljava/util/Collection;)Z" && len(f.Params) == 1 && f.Params[0].Type.K == types.Class {
					ct := f.Params[0].Type
					ct.A = types.MakeArgs([]types.Arg{{V: types.Out, T: e}})
					retype(n, f.Desc, ct)
					break
				}
			}
		}
	}
	if e, ok := arg('l', 0); ok {
		retype("indexOf", "(Ljava/lang/Object;)I", e)
		retype("lastIndexOf", "(Ljava/lang/Object;)I", e)
	}
	if k, ok := arg('m', 0); ok {
		retype("containsKey", "(Ljava/lang/Object;)Z", k)
		retype("get", "(Ljava/lang/Object;)Ljava/lang/Object;", k)
		retype("remove", "(Ljava/lang/Object;)Ljava/lang/Object;", k)
		if v, ok := arg('m', 1); ok {
			retype("containsValue", "(Ljava/lang/Object;)Z", v)
			retype("remove", "(Ljava/lang/Object;Ljava/lang/Object;)Z", k, v)
			retype("getOrDefault", "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;", k, v)
			for _, f := range cls.Methods["getOrDefault"] {
				// @PlatformDependent in Kotlin's Map: a subclass's
				// getOrDefault(K, V) isn't taken as hiding it, as before
				// it was mapped and as kotlinc's tests on a JDK without
				// it expect, though kotlinc wants override on a full one.
				if f.Desc == "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;" {
					f.Platform = true
				}
			}
		}
	}
}

// pureImplementations are the JDK classes that K2 sees as purely
// implementing a Kotlin collection type (FakePureImplementationsProvider),
// as @kotlin.jvm.PurelyImplements does for other Java classes.
var pureImplementations = map[string]string{
	"java/util/ArrayList": "kotlin/collections/MutableList", "java/util/LinkedList": "kotlin/collections/MutableList",
	"java/util/HashSet": "kotlin/collections/MutableSet", "java/util/TreeSet": "kotlin/collections/MutableSet", "java/util/LinkedHashSet": "kotlin/collections/MutableSet",
	"java/util/HashMap": "kotlin/collections/MutableMap", "java/util/TreeMap": "kotlin/collections/MutableMap", "java/util/LinkedHashMap": "kotlin/collections/MutableMap",
	"java/util/concurrent/ConcurrentHashMap": "kotlin/collections/MutableMap", "java/util/concurrent/ConcurrentSkipListMap": "kotlin/collections/MutableMap",
}

// pureInterface returns the Kotlin type Java class cls, being loaded,
// purely implements: the one its @PurelyImplements names, a collection
// type or another, as kotlin.Comparable, or the collection type K2 knows
// a JDK class does, or nil. K2 ignores an annotation naming a
// class that doesn't exist or has another number of type parameters.
// Without Kotlin's standard library, it is a JDK class's Java interface.
func (t *classTable) pureInterface(cls *types.ClassSym, info *classfile.Info) *types.ClassSym {
	name := strings.ReplaceAll(info.PurelyImplements, ".", "/")
	if name == "" {
		name = pureImplementations[cls.Name]
	} else if !t.kotlin {
		return nil
	}
	if !strings.HasPrefix(name, "kotlin/") {
		return nil
	}
	var c *types.ClassSym
	if t.kotlin {
		c = t.kclass(name)
	} else {
		c = t.class(collectionJVM[name])
	}
	if c == nil || len(ensured(c).TypeParams) != len(cls.TypeParams) || len(cls.TypeParams) == 0 {
		return nil
	}
	return c
}

// addPureSuper gives Java class cls, which purely implements Kotlin
// collection type pure, pure as a supertype with cls's type parameters as
// its arguments, not platform types: an ArrayList<String> is a
// MutableList<String>, and not a MutableList<String?>, which it is
// through its Java supertypes.
func addPureSuper(cls, pure *types.ClassSym) {
	if cls.Supers == nil {
		if cls.Super != nil {
			cls.Supers = append(cls.Supers, rawType(cls.Super))
		}
		for _, i := range cls.Interfaces {
			cls.Supers = append(cls.Supers, rawType(i))
		}
	}
	args := cls.This().A.List
	cls.Supers = append(cls.Supers, types.GenericType(pure, slices.Clone(args)))
}

// pureIfaces returns the classes among cls's supertypes, cls purely
// implementing pure, whose members pure's override: pure's Java
// interface, and Collection for a collection type but a map.
func pureIfaces(cls, pure *types.ClassSym) []*types.ClassSym {
	iface := pure.Name
	var ifaces []*types.ClassSym
	seen := map[*types.ClassSym]bool{}
	var walk func(c *types.ClassSym)
	walk = func(c *types.ClassSym) {
		if c == nil || seen[c] {
			return
		}
		seen[c] = true
		if c != cls {
			c.Ensure() // not cls, whose members are being loaded
		}
		if c.Name == iface || c.Name == "java/util/Collection" && kotlinCollectionKinds[iface] != 0 && iface != "java/util/Map" {
			ifaces = append(ifaces, c)
		}
		for _, t := range c.Supers {
			if t.K == types.Class {
				walk(t.C)
			}
		}
		if len(c.Supers) == 0 {
			walk(c.Super)
			for _, i := range c.Interfaces {
				walk(i)
			}
		}
	}
	walk(cls)
	return ifaces
}

// inheritPure gives Java class cls, which purely implements Kotlin
// collection type pure, its own copies of the members it inherits from
// its Java superclasses that override pure's, in terms of its own type
// parameters, for purelyImplement and mapCollectionMembers to retype as
// they do the members cls declares: an AbstractList's add(E) of a
// @PurelyImplements("kotlin.collections.MutableList") class takes its T,
// not a T!. The copies keep the inherited members' JVM descriptors.
func inheritPure(cls, pure *types.ClassSym) {
	if pure == nil {
		return
	}
	arity := map[string]map[int]bool{}
	for _, c := range pureIfaces(cls, pure) {
		for name, fs := range c.Methods {
			for _, f := range fs {
				if !f.Static {
					if arity[name] == nil {
						arity[name] = map[int]bool{}
					}
					arity[name][len(f.Params)] = true
				}
			}
		}
	}
	have := map[string]bool{} // name and descriptor
	for name, fs := range cls.Methods {
		for _, f := range fs {
			have[name+f.Desc] = true
		}
	}
	seen := map[*types.ClassSym]bool{cls: true}
	queue := slices.Clone(cls.Supers)
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		if t.K != types.Class || seen[t.C] {
			continue
		}
		seen[t.C] = true
		if _, ok := kotlinCollectionKinds[t.C.Name]; ok {
			continue
		}
		t.C.Ensure()
		s := classSubst(t)
		for name, fs := range t.C.Methods {
			for _, f := range fs {
				if f.Static || !arity[name][len(f.Params)] || have[name+f.Desc] || f.Private || f.Protected || f.PackagePrivate {
					continue
				}
				have[name+f.Desc] = true
				g := *f
				g.Owner = cls
				g.Params = slices.Clone(f.Params)
				for j, p := range g.Params {
					q := *p
					q.Type = s.Apply(p.Type)
					g.Params[j] = &q
				}
				g.Ret = s.Apply(f.Ret)
				cls.Methods[name] = append(cls.Methods[name], &g)
			}
		}
		supers := t.C.Supers
		if supers == nil {
			if t.C.Super != nil {
				supers = append(supers, rawType(t.C.Super))
			}
			for _, i := range t.C.Interfaces {
				supers = append(supers, rawType(i))
			}
		}
		for _, st := range supers {
			if s != nil {
				st = s.Apply(st)
			}
			queue = append(queue, st)
		}
	}
}

// purelyImplement makes the members of cls, which purely implements
// Kotlin collection type pure, that override pure's take its type
// parameters as they are, not as platform types, as the Kotlin type's
// members do: ArrayList<String>'s add(E) takes a String, not a String!.
// So do their results where the Kotlin member's has them not nullable
// (see pureRet): ArrayList<String>'s get(0) is a String, and its
// iterator() a MutableIterator<String>. Members only Java declares, as
// TreeMap's ceilingKey(K), keep platform types. A member that overrides
// one with a predefined enhancement has it too: HashMap's compute()
// takes a function that may return null, as Map's.
func purelyImplement(cls, pure *types.ClassSym) {
	if pure == nil {
		return
	}
	iface := pure.Name // the Java interface it is on the JVM
	ifaces := pureIfaces(cls, pure)
	own := map[*types.TypeParamSym]bool{}
	for _, p := range cls.TypeParams {
		own[p] = true
	}
	for name, fs := range cls.Methods {
		for i, f := range fs {
			if f.Static || !slices.ContainsFunc(ifaces, func(c *types.ClassSym) bool {
				return slices.ContainsFunc(c.Methods[name], func(g *types.FunSym) bool { return !g.Static && len(g.Params) == len(f.Params) })
			}) {
				continue
			}
			g := *f
			g.Params = slices.Clone(f.Params)
			enhanceJDK(iface, &g)
			for j, p := range g.Params {
				q := *p
				q.Type = notPlatformParams(p.Type, own)
				g.Params[j] = &q
			}
			if k := kotlinMember(pure, f); k != nil {
				g.Ret = pureRet(g.Ret, k.Ret, cls, k.Owner)
			}
			fs[i] = &g
		}
	}
}

// kotlinMember returns the member of Kotlin collection type pure, or of
// its supertypes, that Java method f overrides: of its name and JVM
// descriptor, as List's get(index: Int): E for ArrayList's get(int). Not
// one that the collection type has of its Java interface, with platform
// types, as MutableList's iterator(). Of those of several supertypes, the
// one with a mutable collection result, as Kotlin's override of both:
// MutableCollection's iterator(), a MutableIterator, not List's.
func kotlinMember(pure *types.ClassSym, f *types.FunSym) *types.FunSym {
	var found *types.FunSym
	pure.Supertypes(func(s *types.ClassSym) bool {
		for _, k := range ensured(s).Methods[f.Name] {
			if !k.Static && !k.Ret.P && len(k.Params) == len(f.Params) && jvmDesc(k) == jvmDesc(f) {
				if found == nil || mutableColl(k.Ret) && !mutableColl(found.Ret) {
					found = k
				}
			}
		}
		return true
	})
	return found
}

// mutableColl reports whether t is a mutable collection type, MutableList.
func mutableColl(t types.Type) bool {
	return t.K == types.Class && t.C != nil && t.C.ReadOnly != nil
}

// pureRet returns ft, the result of a Java method of cls, which purely
// implements a Kotlin collection type, as the result kt of the Kotlin
// member of owner it overrides makes it, as K2 enhances it from what it
// overrides: where kt has one of owner's type parameters not nullable, ft
// has cls's of its place, not a platform type, so ArrayList<String>'s
// get(0) is a String; and where kt has a collection type of ft's class,
// ft is that Kotlin type, with its type arguments so made, so its
// iterator() is a MutableIterator<String>, also where the copy of a
// superclass's member (see inheritPure) has it not a platform type. A
// result that kt has nullable, Map's get's V?, is left as it is, as is
// one of another class (ConcurrentHashMap's keySet(), a KeySetView).
func pureRet(ft, kt types.Type, cls, owner *types.ClassSym) types.Type {
	switch {
	case kt.N || kt.P:
		return ft
	case kt.K == types.TypeParam:
		i := slices.Index(owner.TypeParams, kt.Param())
		if i < 0 || i >= len(cls.TypeParams) || !ft.IsParam() || ft.Param() != cls.TypeParams[i] || !ft.P {
			return ft
		}
		ft.N, ft.P = false, false
		return ft
	case kt.K == types.Class && ft.K == types.Class && kt.C != nil && ft.C != nil && jvmClassName(kt.C) == jvmClassName(ft.C):
		if kt.A.Len() != ft.A.Len() {
			return ft
		}
		args := slices.Clone(ft.A.List)
		for j, a := range args {
			b := kt.A.Get(j)
			if a.V == types.Star || b.V == types.Star || a.V != b.V {
				return ft
			}
			args[j].T = pureRet(a.T, b.T, cls, owner)
		}
		ft.C, ft.N, ft.P, ft.F = kt.C, false, false, false
		ft.A = types.MakeArgs(args)
		return ft
	}
	return ft
}

// jvmClassName returns the name of the JVM class of c: a Kotlin
// collection type is named for its Java interface, java/util/List for
// List and MutableList. Not c.Java's, which c's loading sets, maybe on
// another goroutine: that class is rawClass(c.Name).
func jvmClassName(c *types.ClassSym) string {
	return c.Name
}

// notPlatformParams returns t with the occurrences of the type parameters
// ps, in it and its arguments, not platform types.
func notPlatformParams(t types.Type, ps map[*types.TypeParamSym]bool) types.Type {
	if t.IsParam() && ps[t.Param()] && t.P {
		t.N, t.P = false, false
		return t
	}
	if t.K != types.Class || t.A == nil {
		return t
	}
	args := slices.Clone(t.A.List)
	for i, a := range args {
		if a.V != types.Star {
			args[i].T = notPlatformParams(a.T, ps)
		}
	}
	t.A = types.MakeArgs(args)
	return t
}

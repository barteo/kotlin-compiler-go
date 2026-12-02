package vm

// This file has ConcurrentSkipListMap: a TreeMap's sorted nodes and
// natives (natives_tree.go), with its own view classes, behind the
// monitor of the map, rejecting nulls, with weakly consistent iterators
// and immutable entries, as the JDK's.

import "strings"

// skipListNatives are the TreeMap natives ConcurrentSkipListMap reuses.
type skipListNatives struct {
	mapN, setN, valuesN, entryN, iterN []any
	cmp                                func(t *Thread, o *Object) (*Object, *Object)
}

func regSkipListMap(n skipListNatives) {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		bif  = "Ljava/util/function/BiFunction;"
		cnm  = "Ljava/util/concurrent/ConcurrentNavigableMap;"
		csm  = "java/util/concurrent/ConcurrentSkipListMap"
		cmpD = "Ljava/util/Comparator;"
	)
	tv := func(a []Value) *treeView { return a[0].R.native.(*treeView) }
	// The arguments that must not be null, by method.
	nonNull := map[string][]int{
		"get(" + obj + ")" + obj:                                          {1},
		"getOrDefault(" + obj + obj + ")" + obj:                           {1},
		"containsKey(" + obj + ")Z":                                       {1},
		"containsValue(" + obj + ")Z":                                     {1},
		"remove(" + obj + ")" + obj:                                       {1},
		"remove(" + obj + obj + ")Z":                                      {1},
		"put(" + obj + obj + ")" + obj:                                    {1, 2},
		"putIfAbsent(" + obj + obj + ")" + obj:                            {1, 2},
		"replace(" + obj + obj + ")" + obj:                                {1, 2},
		"replace(" + obj + obj + obj + ")Z":                               {1, 2, 3},
		"computeIfAbsent(" + obj + "Ljava/util/function/Function;)" + obj: {1, 2},
		"computeIfPresent(" + obj + bif + ")" + obj:                       {1, 2},
		"compute(" + obj + bif + ")" + obj:                                {1, 2},
		"merge(" + obj + obj + bif + ")" + obj:                            {1, 2, 3},
		"forEach(Ljava/util/function/BiConsumer;)V":                       {1},
		"replaceAll(" + bif + ")V":                                        {1},
		"contains(" + obj + ")Z":                                          {1},
		"remove(" + obj + ")Z":                                            {1},
	}
	for _, m := range []string{"lower", "floor", "ceiling", "higher"} {
		nonNull[m+"Entry("+obj+")Ljava/util/Map$Entry;"] = []int{1}
		nonNull[m+"Key("+obj+")"+obj] = []int{1}
		nonNull[m+"("+obj+")"+obj] = []int{1}
	}
	for _, m := range []string{"Map", "Set"} {
		nonNull["sub"+m+"("+obj+"Z"+obj+"Z)"] = []int{1, 3}
		nonNull["sub"+m+"("+obj+obj+")"] = []int{1, 2}
		nonNull["head"+m+"("+obj+"Z)"] = []int{1}
		nonNull["tail"+m+"("+obj+"Z)"] = []int{1}
		nonNull["head"+m+"("+obj+")"] = []int{1}
		nonNull["tail"+m+"("+obj+")"] = []int{1}
	}
	nulls := func(key string) []int {
		if idx, ok := nonNull[key]; ok {
			return idx
		}
		// The sub-map and sub-set methods, by their parameters.
		return nonNull[key[:strings.IndexByte(key, ')')+1]]
	}
	// locked wraps the natives of the map or its views with the map's
	// monitor and the null checks.
	locked := func(ns []any) []any {
		out := make([]any, 0, len(ns))
		for i := 0; i < len(ns); i += 2 {
			key, f := ns[i].(string), ns[i+1].(Native)
			idx := nulls(key)
			out = append(out, key, nat(func(t *Thread, a []Value) (Value, *Object) {
				for _, j := range idx {
					if a[j].R == nil {
						return void, t.npe("")
					}
				}
				m := tv(a).t.conc.monitor()
				m.enter(t)
				v, exc := f(t, a)
				m.exit(t)
				return v, exc
			}))
		}
		return out
	}
	// covariant gives the map natives the return types of
	// ConcurrentNavigableMap's overrides.
	covariant := func(ns []any) []any {
		var out []any
		for i := 0; i < len(ns); i += 2 {
			key := ns[i].(string)
			name := key[:strings.IndexByte(key, '(')]
			switch {
			case key == "keySet()Ljava/util/Set;":
				key = "keySet()Ljava/util/NavigableSet;"
			case name == "subMap" || name == "headMap" || name == "tailMap" || name == "descendingMap":
				key = key[:strings.IndexByte(key, ')')+1] + cnm
			default:
				continue
			}
			out = append(out, key, ns[i+1])
		}
		return out
	}
	extra := []any{
		"getOrDefault(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := t.tget(tv(a), a[1].R)
			if x == nil {
				return a[2], exc
			}
			return Ref(x.val), nil
		}),
		"remove(" + obj + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return Bool(false), nil
			}
			x, exc := t.tget(tv(a), a[1].R)
			if x == nil {
				return Bool(false), exc
			}
			if eq, exc := t.keyEq(x.val, a[2].R); exc != nil || !eq {
				return Bool(false), exc
			}
			tv(a).t.removeNode(x)
			return Bool(true), nil
		}),
	}
	mapN := append(append(append([]any{}, n.mapN...), covariant(n.mapN)...), extra...)
	newMap := func(o, cmp *Object) *treeView {
		v := &treeView{t: &treeMap{cmp: cmp, conc: o}}
		o.native = v
		return v
	}
	putAll := func(t *Thread, v *treeView, from *Object) *Object {
		ks, vs, exc := t.mapEntries(from)
		if exc != nil {
			return exc
		}
		for i, k := range ks {
			if k == nil || vs[i] == nil {
				return t.npe("")
			}
			if _, _, exc := t.tput(v, k, vs[i], false); exc != nil {
				return exc
			}
		}
		return nil
	}
	// TreeMap's descriptors of the covariant methods are registered too,
	// for the views; the class itself declares only its own.
	reg(csm, locked(mapN)...)
	reg(csm,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			newMap(a[0].R, nil)
			return void, nil
		}),
		"<init>("+cmpD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			newMap(a[0].R, a[1].R)
			return void, nil
		}),
		"<init>(Ljava/util/Map;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, putAll(t, newMap(a[0].R, nil), a[1].R)
		}),
		"<init>(Ljava/util/SortedMap;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := n.cmp(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			return void, putAll(t, newMap(a[0].R, c), a[1].R)
		}),
		"clone()Ljava/util/concurrent/ConcurrentSkipListMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := tv(a)
			m := v.t.conc.monitor()
			m.enter(t)
			defer m.exit(t)
			o := cloneObject(a[0].R)
			w := newMap(o, v.t.cmp)
			for _, x := range v.t.nodes {
				w.t.nodes = append(w.t.nodes, &hnode{key: x.key, val: x.val})
			}
			return Ref(o), nil
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			eq, exc := t.mapEquals(a[0].R, a[1].R)
			return Bool(eq), exc
		}),
	)
	defGoClass(csmPrefix+"SubMap", "java/util/AbstractMap", []string{"java/util/concurrent/ConcurrentNavigableMap", "java/lang/Cloneable", "java/io/Serializable"}, locked(mapN)...)
	defGoClass(csmPrefix+"KeySet", "java/util/AbstractSet", []string{"java/util/NavigableSet"}, locked(n.setN)...)
	defGoClass(csmPrefix+"Values", "java/util/AbstractCollection", nil, locked(n.valuesN)...)
	defGoClass(csmPrefix+"EntrySet", "java/util/AbstractSet", nil, locked(n.entryN)...)
	defGoClass(csmPrefix+"Iter", "", []string{"java/util/Iterator"}, n.iterN...)
}

package codegen

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// A specialMember is a member of a built-in type whose JVM method has
// another name than the Kotlin one (kotlinc's BuiltinSpecialProperties
// and BuiltinMethodsWithDifferentJvmName): super is the JVM class of the
// built-in type, params the Kotlin parameters' descriptors.
type specialMember struct {
	super, params, name, desc string
}

var specialMembers = map[string][]specialMember{
	"size":     {{"java/util/Collection", "", "size", "()I"}, {"java/util/Map", "", "size", "()I"}},
	"length":   {{"java/lang/CharSequence", "", "length", "()I"}},
	"get":      {{"java/lang/CharSequence", "I", "charAt", "(I)C"}},
	"keys":     {{"java/util/Map", "", "keySet", "()Ljava/util/Set;"}},
	"values":   {{"java/util/Map", "", "values", "()Ljava/util/Collection;"}},
	"entries":  {{"java/util/Map", "", "entrySet", "()Ljava/util/Set;"}},
	"removeAt": {{"java/util/List", "I", "remove", "(I)Ljava/lang/Object;"}},
	"toByte":   {{"java/lang/Number", "", "byteValue", "()B"}},
	"toShort":  {{"java/lang/Number", "", "shortValue", "()S"}},
	"toInt":    {{"java/lang/Number", "", "intValue", "()I"}},
	"toLong":   {{"java/lang/Number", "", "longValue", "()J"}},
	"toFloat":  {{"java/lang/Number", "", "floatValue", "()F"}},
	"toDouble": {{"java/lang/Number", "", "doubleValue", "()D"}},
}

// specialJVM returns the JVM name and descriptor that kotlinc calls a
// member named name, with parameters of descriptors params, of a Kotlin
// class cls by, where it overrides a built-in member whose JVM method
// has another name: Collection's size(), CharSequence's length() and
// charAt(int), Map's keySet(), MutableList's remove(int), Number's
// intValue() and the others, which the class has as bridges to its own
// getSize(), get(int), removeAt(int) and toInt().
func specialJVM(cls *types.ClassSym, name, params string) (string, string, bool) {
	cands := specialMembers[name]
	if len(cands) == 0 || cls == nil || cls.Java != nil || cls.Value {
		return "", "", false
	}
	for _, m := range cands {
		if m.params != params || cls.Name == m.super {
			continue
		}
		found := false
		cls.Supertypes(func(s *types.ClassSym) bool {
			found = s.Name == m.super
			return !found
		})
		if found {
			return m.name, m.desc, true
		}
	}
	return "", "", false
}

// specialMember returns specialJVM's name and descriptor for f, a member
// function or getter of a class cls that isn't private, static or an
// extension.
func specialFun(cls *types.ClassSym, f *types.FunSym) (string, string, bool) {
	if f == nil || f.Private || f.Static || f.Ext || len(f.Contexts) > 0 || f.Owner == nil || f.Owner.Value || f.Owner.Java != nil {
		return "", "", false
	}
	if strings.Contains(f.JVM(), "-") || types.Unboxed(f.Ret) {
		return "", "", false // mangled for a value class, which kotlinc calls
	}
	params := ""
	for _, p := range f.Params {
		params += desc(p.Type)
	}
	if _, _, ok := specialJVM(f.Owner, f.Name, params); !ok {
		return "", "", false // a member of a class without the bridge, as kc writes it
	}
	return specialJVM(cls, f.Name, params)
}

// specialProp returns specialJVM's name and descriptor for the getter of
// p, a member property of a class cls.
func specialProp(cls *types.ClassSym, p *types.VarSym) (string, string, bool) {
	if p.Kind != types.Prop || p.Private || len(p.Contexts) > 0 || p.Owner == nil || p.Owner.Value || p.Owner.Java != nil ||
		p.Getter != nil && (p.Getter.Ext || p.Getter.Static) {
		return "", "", false
	}
	if _, _, ok := specialJVM(p.Owner, p.Name, ""); !ok {
		return "", "", false // a member of a class without the bridge, as kc writes it
	}
	return specialJVM(cls, p.Name, "")
}

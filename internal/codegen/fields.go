package codegen

import (
	"slices"
	"strconv"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// RenameFields names the fields of the program's classes that would have
// the name of another field of their class as kotlinc's
// RenameFieldsLowering does, before code generation starts: a class holds
// its companion object's fields (see VarSym.StaticField), which may have
// the names of its own properties'. The public and protected fields keep
// their names (see VarSym.PublicField), then the static ones, the
// companion's, then the class's own; each later field of a name gets
// $1, $2 and so on after it (VarSym.JVMFieldName). Two public ones keep
// clashing, which the checker reports.
//
// It changes the symbols in place, after the checks.
func RenameFields(files []*syntax.File) {
	for _, cd := range ProgramClasses(files) {
		renameFields(cd)
	}
}

// renameFields renames the fields of class cd that clash (see
// RenameFields).
func renameFields(cd *syntax.ClassDecl) {
	cls := cd.Sym
	if cls.Companion == nil || cls.Interface || cls.Annotation {
		return
	}
	type field struct {
		p     *types.VarSym
		group int // the order in which names are given: see RenameFields
	}
	var fields []field
	add := func(p *types.VarSym, static bool) {
		switch {
		case p.PublicField():
			fields = append(fields, field{p, 0})
		case static:
			fields = append(fields, field{p, 1})
		default:
			fields = append(fields, field{p, 2})
		}
	}
	// As genClass adds them.
	for _, p := range cls.Props {
		if !p.HasField() || p.Const || p.StaticField() && p.ConstOwner() != cls || refNoField(p.Decl) {
			continue
		}
		add(p, p.StaticField())
	}
	moved := companionFields(cd)
	if len(moved) == 0 {
		return
	}
	for _, p := range moved {
		add(p, true)
	}
	for _, pd := range constDecls(cd) {
		fields = append(fields, field{pd.Sym, 0}) // which kc never renames
	}
	slices.SortStableFunc(fields, func(a, b field) int { return a.group - b.group })
	count := map[string]int{}
	for _, e := range cls.Entries {
		count[e]++ // an enum entry's public field, which comes first
	}
	for _, f := range fields {
		name := f.p.Name
		if n := count[name]; n > 0 && f.group > 0 {
			f.p.JVMFieldName = name + "$" + strconv.Itoa(n)
		}
		count[name]++
	}
}

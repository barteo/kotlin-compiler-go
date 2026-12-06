package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// -Xjspecify-annotations (Library.SetJSpecify) sets the report level of
// jSpecify's annotations, of its 1.0 release's package and its earlier
// versions', as kotlinc's JavaTypeEnhancementState does: strict, kotlinc
// 2.5's default, makes types by them (javaNullability, NullMarked); warn
// only warns by them, as kotlinc 2.5 does by Chromium's annotations,
// which are jSpecify's under other names (see jsr305.go); ignore leaves
// them out, and with them the defaults of JSR-305 and Chromium
// (defaultsDisabled).
//
// The checker reads them under the levels other than strict from a view
// of a Java class's classfile.Info (loadJava) in which they are
// Chromium's, for warn, or absent, for ignore: no other reader of
// nullability has to know of the level.

// jspecifyWarn maps the descriptors of jSpecify's annotations, as
// kotlinc's JvmAnnotationNames knows them, to what stands for them at
// report level warn: Chromium's annotations, which kotlinc 2.5 warns by
// as jSpecify's, and for @NullnessUnspecified jsr305Unknown, which keeps a
// type a platform type for warnings, whatever the defaults around it say.
var jspecifyWarn = map[string]string{
	"Lorg/jspecify/annotations/Nullable;":            chromiumNullable,
	"Lorg/jspecify/nullness/Nullable;":               chromiumNullable,
	"Lorg/jspecify/annotations/NonNull;":             chromiumNonNull,
	"Lorg/jspecify/annotations/NullMarked;":          chromiumNullMarked,
	"Lorg/jspecify/nullness/NullMarked;":             chromiumNullMarked,
	"Lorg/jspecify/annotations/NullUnmarked;":        chromiumNullUnmarked,
	"Lorg/jspecify/nullness/NullUnmarked;":           chromiumNullUnmarked,
	"Lorg/jspecify/annotations/NullnessUnspecified;": jsr305Unknown,
	"Lorg/jspecify/nullness/NullnessUnspecified;":    jsr305Unknown,
}

// jspecifyStrict reports whether jSpecify's annotations make types, at
// report level strict.
func (t *classTable) jspecifyStrict() bool {
	return t.jspecify == levelUnset || t.jspecify == LevelStrict
}

// defaultsDisabled reports whether the defaults of null-marked code and
// of JSR-305's qualifier aren't read: kotlinc's
// disabledDefaultAnnotations, with JSR-305 off or jSpecify ignored.
func (t *classTable) defaultsDisabled() bool {
	return t.jsr.disabled() || t.jspecify == LevelIgnore
}

// loadJava loads the class of internal name name from the class path, as
// the checker reads the nullability of its Java declarations: under a
// report level of jSpecify's annotations other than strict, a copy of
// it with them as that level makes them (jspecifyView). The class path's
// Info is shared, so it is never changed.
func (t *classTable) loadJava(name string) (*classfile.Info, error) {
	info, err := t.cp.Load(name)
	if err != nil {
		return nil, err
	}
	return t.javaView(info), nil
}

// javaView returns info, the class path's, as loadJava returns it.
func (t *classTable) javaView(info *classfile.Info) *classfile.Info {
	if t.jspecifyStrict() || info.Kotlin != nil {
		return info
	}
	root := t.root()
	if v, ok := root.jspecifyViews.Load(info); ok {
		return v.(*classfile.Info)
	}
	v, _ := root.jspecifyViews.LoadOrStore(info, t.jspecifyView(info))
	return v.(*classfile.Info)
}

// jspecifyView returns info, or a copy of it in which jSpecify's
// annotations are as t.jspecify, warn or ignore, makes them: Chromium's
// (jspecifyWarn), or absent. Those on the top of type parameters' bounds
// (BoundAnnotations) are Chromium's too at warn, which give the bounds
// for warnings only (types.TypeParamSym.WarnBound); the type annotations
// on bounds are absent at either, and no class or method is null-marked
// by them.
func (t *classTable) jspecifyView(info *classfile.Info) *classfile.Info {
	warn := t.jspecify == LevelWarn
	adjust := func(as []string) []string {
		if !slices.ContainsFunc(as, func(a string) bool { _, ok := jspecifyWarn[a]; return ok }) {
			return as
		}
		out := make([]string, 0, len(as))
		for _, a := range as {
			if w, ok := jspecifyWarn[a]; !ok {
				out = append(out, a)
			} else if warn {
				out = append(out, w)
			}
		}
		return out
	}
	bounds := func(bs [][]string) [][]string {
		var out [][]string
		for i, as := range bs {
			if kept := adjust(as); !slices.Equal(kept, as) {
				if out == nil {
					out = slices.Clone(bs)
				}
				out[i] = kept
			}
		}
		if out == nil {
			return bs
		}
		return out
	}
	typeNulls := func(ns []classfile.TypeNull) []classfile.TypeNull {
		var out []classfile.TypeNull
		for i, n := range ns {
			w, ok := jspecifyWarn[n.Desc]
			if !ok {
				if out != nil {
					out = append(out, n)
				}
				continue
			}
			if out == nil {
				out = append(make([]classfile.TypeNull, 0, len(ns)), ns[:i]...)
			}
			if warn && n.Target != classfile.TargetClassTypeParamBound && n.Target != classfile.TargetTypeParamBound {
				n.Desc = w
				out = append(out, n)
			}
		}
		if out == nil {
			return ns
		}
		return out
	}
	members := func(ms []classfile.Member) []classfile.Member {
		out := slices.Clone(ms)
		for i := range out {
			m := &out[i]
			m.Annotations = adjust(m.Annotations)
			if m.ParamAnnotations != nil {
				ps := make([][]string, len(m.ParamAnnotations))
				for j, as := range m.ParamAnnotations {
					ps[j] = adjust(as)
				}
				m.ParamAnnotations = ps
			}
			m.BoundAnnotations = bounds(m.BoundAnnotations)
			m.TypeNulls = typeNulls(m.TypeNulls)
			m.NullMarked = 0
		}
		return out
	}
	v := *info
	v.Visible, v.Invisible = adjust(info.Visible), adjust(info.Invisible)
	v.Fields, v.Methods = members(info.Fields), members(info.Methods)
	v.BoundAnnotations = bounds(info.BoundAnnotations)
	v.TypeNulls = typeNulls(info.TypeNulls)
	v.NullMarked = 0
	return &v
}

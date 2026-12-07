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
	if t.jspecifyStrict() && t.annView == nil || info.Kotlin != nil {
		return info
	}
	root := t.root()
	if v, ok := root.jspecifyViews.Load(info); ok {
		return v.(*classfile.Info)
	}
	v, _ := root.jspecifyViews.LoadOrStore(info, t.jspecifyView(info))
	return v.(*classfile.Info)
}

// viewDesc returns what stands for the annotation of descriptor a in the
// view of a Java class that jspecifyView makes, "" if it is absent there,
// and whether that differs from a. typeUse is set for a type annotation
// (classfile.TypeNull, or one on a type parameter's bound).
func (t *classTable) viewDesc(a string, typeUse bool) (string, bool) {
	if w, ok := jspecifyWarn[a]; ok {
		switch {
		case t.jspecifyStrict():
			return a, false
		case t.jspecify == LevelWarn:
			return w, true
		}
		return "", true
	}
	if r, ok := t.annView[a]; ok {
		if typeUse {
			return r.typeUse, true
		}
		return r.decl, true
	}
	return a, false
}

// jspecifyView returns info, or a copy of it in which jSpecify's
// annotations are as t.jspecify, warn or ignore, makes them: Chromium's
// (jspecifyWarn), or absent, and the other annotations whose report
// levels -Xnullability-annotations changes are as t.annView makes them.
// Those of jSpecify on the top of type parameters' bounds
// (BoundAnnotations) are Chromium's too at warn, which give the bounds
// for warnings only (types.TypeParamSym.WarnBound); its type annotations
// inside bounds are absent at either. What is null-marked is read again
// from the annotations of the view where they differ.
func (t *classTable) jspecifyView(info *classfile.Info) *classfile.Info {
	adjust := func(as []string, typeUse bool) []string {
		if !slices.ContainsFunc(as, func(a string) bool { _, changed := t.viewDesc(a, typeUse); return changed }) {
			return as
		}
		out := make([]string, 0, len(as))
		for _, a := range as {
			if w, _ := t.viewDesc(a, typeUse); w != "" {
				out = append(out, w)
			}
		}
		return out
	}
	bounds := func(bs [][]string) [][]string {
		var out [][]string
		for i, as := range bs {
			if kept := adjust(as, true); !slices.Equal(kept, as) {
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
			w, changed := t.viewDesc(n.Desc, true)
			if !changed {
				if out != nil {
					out = append(out, n)
				}
				continue
			}
			if out == nil {
				out = append(make([]classfile.TypeNull, 0, len(ns)), ns[:i]...)
			}
			_, jspecify := jspecifyWarn[n.Desc]
			if w != "" && (!jspecify || n.Target != classfile.TargetClassTypeParamBound && n.Target != classfile.TargetTypeParamBound) {
				n.Desc = w
				out = append(out, n)
			}
		}
		if out == nil {
			return ns
		}
		return out
	}
	members := func(ms []classfile.Member, methods bool) []classfile.Member {
		out := slices.Clone(ms)
		for i := range out {
			m := &out[i]
			as := adjust(m.Annotations, false)
			if methods && (!t.jspecifyStrict() || !slices.Equal(as, m.Annotations)) {
				m.NullMarked = classfile.NullMarkedOf(as)
			}
			m.Annotations = as
			if m.ParamAnnotations != nil {
				ps := make([][]string, len(m.ParamAnnotations))
				for j, as := range m.ParamAnnotations {
					ps[j] = adjust(as, false)
				}
				m.ParamAnnotations = ps
			}
			m.BoundAnnotations = bounds(m.BoundAnnotations)
			m.TypeNulls = typeNulls(m.TypeNulls)
		}
		return out
	}
	v := *info
	v.Visible, v.Invisible = adjust(info.Visible, false), adjust(info.Invisible, false)
	if !t.jspecifyStrict() || !slices.Equal(v.Visible, info.Visible) || !slices.Equal(v.Invisible, info.Invisible) {
		v.NullMarked = classfile.NullMarkedOf(v.Visible, v.Invisible)
	}
	v.Fields, v.Methods = members(info.Fields, false), members(info.Methods, true)
	v.BoundAnnotations = bounds(info.BoundAnnotations)
	v.TypeNulls = typeNulls(info.TypeNulls)
	return &v
}

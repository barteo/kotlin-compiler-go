package check

import (
	"slices"
	"strings"
	"sync"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The Java annotations that kotlinc reads nullability from but only
// warns by, under its default report levels (-Xjsr305=warn): JSR-305's
// nicknames of its type qualifier (@TypeQualifierNickname, as Spring's
// @Nullable or a project's @MyNonnull) and its defaults
// (@TypeQualifierDefault, as @ParametersAreNonnullByDefault or Spring's
// @NonNullApi on a package), androidx's RecentlyNonNull and
// RecentlyNullable, and Vert.x's @Nullable. They leave a Java declaration's platform type as it
// is, and give it the nullability that kotlinc's warnings judge it by
// (types.WarnNull): RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
// where it is nullable, TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS where it
// is not null, and the null checks, such as UNNECESSARY_SAFE_CALL.
//
// What an annotation class means to JSR-305 is read from its class
// file's (or Java source's) annotations, by classpath.Path.Load, which
// doesn't load it as a class: annotation classes are read while a class
// is loaded, and reading them as classes there could load that class
// again.

const (
	androidxRecentlyNonNull  = "Landroidx/annotation/RecentlyNonNull;"
	androidxRecentlyNullable = "Landroidx/annotation/RecentlyNullable;"
	vertxNullable            = "Lio/vertx/codegen/annotations/Nullable;"
	jsr305Nickname           = "Ljavax/annotation/meta/TypeQualifierNickname;"
	jsr305CheckForNull       = "Ljavax/annotation/CheckForNull;"
	jsr305Nullable           = "Ljavax/annotation/Nullable;"
	packageInfoClass         = "package-info"
)

// jsr305Info is what JSR-305's meta-annotations make an annotation class.
type jsr305Info struct {
	// nickname is set on a nickname of the type qualifier, and defaults
	// are the ElementType names of a default of it, nil if it isn't one.
	nickname bool
	defaults []string
	// null is the nullability of the qualifier the nickname or default
	// stands for: WarnNone for @Nonnull(when = UNKNOWN), or if it has
	// none.
	null types.WarnNull
}

// jsr305Cache holds what Path.Load's classes are to JSR-305: by
// annotation descriptor, and the annotations of each package, by
// internal name.
type jsr305Cache struct {
	mu   sync.Mutex
	anns map[string]jsr305Info
	pkgs map[string][]string
}

// jsr305Annotation returns what the annotation class of descriptor desc
// is to JSR-305; depth bounds the nicknames followed.
func (t *classTable) jsr305Annotation(desc string, depth int) jsr305Info {
	if t.cp == nil || !strings.HasPrefix(desc, "L") || !strings.HasSuffix(desc, ";") {
		return jsr305Info{}
	}
	if name := desc[1 : len(desc)-1]; jdkPackage(name) && !strings.HasPrefix(name, "javax/annotation/") {
		// But JSR-305's own, as @ParametersAreNonnullByDefault.
		return jsr305Info{}
	}
	c := &t.jsr305
	c.mu.Lock()
	ji, ok := c.anns[desc]
	c.mu.Unlock()
	if ok {
		return ji
	}
	name := desc[1 : len(desc)-1]
	if t.cp.Has(name) {
		if info, err := t.cp.Load(name); err == nil && info.Access&classfile.AccAnnotation != 0 {
			ji = t.readJSR305(info, depth)
		}
	}
	c.mu.Lock()
	if c.anns == nil {
		c.anns = map[string]jsr305Info{}
	}
	c.anns[desc] = ji
	c.mu.Unlock()
	return ji
}

// readJSR305 reads what annotation class info is to JSR-305.
func (t *classTable) readJSR305(info *classfile.Info, depth int) jsr305Info {
	as := slices.Concat(info.Visible, info.Invisible)
	ji := jsr305Info{nickname: slices.Contains(as, jsr305Nickname), defaults: info.QualifierDefault}
	if !ji.nickname && ji.defaults == nil {
		return jsr305Info{}
	}
	nn, n := false, false
	for _, a := range as {
		switch a {
		case classfile.JSR305Nonnull:
			switch info.NonnullWhen {
			case "":
				nn = true
			case "MAYBE", "NEVER":
				n = true
			}
		case jsr305CheckForNull, jsr305Nullable:
			n = true
		case jsr305Nickname, "Ljavax/annotation/meta/TypeQualifierDefault;":
		default:
			// A default of a nickname's qualifier, as a default
			// annotated @MyNonnull.
			if depth < 2 && a != "L"+info.Name+";" {
				if q := t.jsr305Annotation(a, depth+1); q.nickname {
					nn, n = nn || q.null == types.WarnNotNull, n || q.null == types.WarnNullable
				}
			}
		}
	}
	ji.null = warnOf(nn, n)
	return ji
}

// warnOf returns the nullability that not-null and nullable qualifiers
// give a type: none with both, as conflicting annotations leave it.
func warnOf(notNull, nullable bool) types.WarnNull {
	switch {
	case notNull == nullable:
		return types.WarnNone
	case notNull:
		return types.WarnNotNull
	}
	return types.WarnNullable
}

// packageAnnotations returns the descriptors of the annotations of the
// package of class name, from its package-info class.
func (t *classTable) packageAnnotations(name string) []string {
	if t.cp == nil {
		return nil
	}
	i := strings.LastIndexByte(name, '/')
	if i < 0 {
		return nil
	}
	pkg := name[:i]
	c := &t.jsr305
	c.mu.Lock()
	as, ok := c.pkgs[pkg]
	c.mu.Unlock()
	if ok {
		return as
	}
	if pi := pkg + "/" + packageInfoClass; t.cp.Has(pi) {
		if info, err := t.cp.Load(pi); err == nil {
			as = slices.Concat(info.Visible, info.Invisible)
		}
	}
	c.mu.Lock()
	if c.pkgs == nil {
		c.pkgs = map[string][]string{}
	}
	c.pkgs[pkg] = as
	c.mu.Unlock()
	return as
}

// jsr305Scope is the defaults of JSR-305's qualifier that a declaration
// is annotated with: those that apply to its members.
type jsr305Scope []jsr305Info

// jsr305Defaults returns the defaults among the annotations as, or nil.
func (t *classTable) jsr305Defaults(as []string) jsr305Scope {
	var out jsr305Scope
	for _, a := range as {
		if ji := t.jsr305Annotation(a, 0); ji.defaults != nil {
			out = append(out, ji)
		}
	}
	return out
}

// jsr305Scopes returns the defaults of the declarations around the
// members of the Java class info, the nearest first: the class's, its
// outer classes', and its package's; nil if none has one. A method's own
// defaults come before them for its result and parameters.
func (t *classTable) jsr305Scopes(info *classfile.Info) []jsr305Scope {
	if t.cp == nil || jdkPackage(info.Name) {
		return nil
	}
	var scopes []jsr305Scope
	add := func(as []string) {
		if d := t.jsr305Defaults(as); d != nil {
			scopes = append(scopes, d)
		}
	}
	add(slices.Concat(info.Visible, info.Invisible))
	for k, in := 0, info.Inner; in != nil && in.Outer != "" && k < 16; k++ {
		outer, err := t.cp.Load(in.Outer)
		if err != nil {
			break
		}
		add(slices.Concat(outer.Visible, outer.Invisible))
		in = outer.Inner
	}
	add(t.packageAnnotations(info.Name))
	return scopes
}

// warnNull returns the nullability, for warnings, that a Java
// declaration's annotations own give its type at position pos, an
// ElementType name: METHOD for a method's result, PARAMETER or FIELD.
// A nullability annotation that isn't only for warnings decides its type
// itself (enhance), and an explicit JSR-305 qualifier comes before the
// defaults, which come from the nearest of scopes that has one for pos.
func (t *classTable) warnNull(own []string, scopes []jsr305Scope, pos string) types.WarnNull {
	nn, n, explicit := false, false, false
	for _, a := range own {
		if _, ok := javaNullability[a]; ok {
			return types.WarnNone
		}
		switch a {
		case androidxRecentlyNonNull:
			nn, explicit = true, true
		case androidxRecentlyNullable, vertxNullable:
			n, explicit = true, true
		default:
			if ji := t.jsr305Annotation(a, 0); ji.nickname {
				explicit = true
				nn, n = nn || ji.null == types.WarnNotNull, n || ji.null == types.WarnNullable
			}
		}
	}
	if explicit {
		return warnOf(nn, n)
	}
	for _, scope := range scopes {
		found := false
		for _, ji := range scope {
			if slices.Contains(ji.defaults, pos) || slices.Contains(ji.defaults, "TYPE_USE") {
				found = true
				nn, n = nn || ji.null == types.WarnNotNull, n || ji.null == types.WarnNullable
			}
		}
		if found {
			return warnOf(nn, n)
		}
	}
	return types.WarnNone
}

// agreeWithOverridden keeps the nullability, for warnings, of the result
// and parameters of Java method f, of member m of class info, only where
// the methods it overrides have the same: kotlinc merges an override's
// nullability with theirs, and where they differ, as where one is
// annotated as not null and the other as nullable or not at all, or one
// is a JDK class's, the outcome isn't certain.
func (t *classTable) agreeWithOverridden(f *types.FunSym, m classfile.Member, info *classfile.Info) {
	if f.Static || m.Name == "<init>" || m.Access&classfile.AccPrivate != 0 {
		return
	}
	n := descParams(m.Desc)
	seen := map[string]bool{}
	queue := append([]string{info.Super}, info.Interfaces...)
	for k := 0; k < len(queue) && k < 64; k++ {
		name := queue[k]
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		s, err := t.cp.Load(name)
		if err != nil {
			continue
		}
		queue = append(append(queue, s.Super), s.Interfaces...)
		var scopes []jsr305Scope
		for _, m2 := range s.Methods {
			if m2.Name != m.Name || m2.Access&(classfile.AccStatic|classfile.AccPrivate|classfile.AccSynthetic|classfile.AccBridge) != 0 || descParams(m2.Desc) != n {
				continue
			}
			if jdkPackage(name) {
				f.WarnRet = types.WarnNone
				for _, p := range f.Params {
					p.WarnNull = types.WarnNone
				}
				return
			}
			if scopes == nil {
				scopes = t.jsr305Scopes(s)
			}
			own := scopes
			if d := t.jsr305Defaults(m2.Annotations); d != nil {
				own = append([]jsr305Scope{d}, scopes...)
			}
			if f.WarnRet != types.WarnNone && t.warnNull(classfile.Nullability(m2.Annotations, m2.When), own, "METHOD") != f.WarnRet {
				f.WarnRet = types.WarnNone
			}
			off := n - len(m2.ParamAnnotations)
			for j, p := range f.Params {
				if p.WarnNull == types.WarnNone {
					continue
				}
				var as []string
				if i := j - off; i >= 0 && i < len(m2.ParamAnnotations) {
					as = classfile.Nullability(m2.ParamAnnotations[i], paramWhen(m2, i))
				}
				if t.warnNull(as, own, "PARAMETER") != p.WarnNull {
					p.WarnNull = types.WarnNone
				}
			}
		}
	}
}

// descParams returns the number of parameters of method descriptor desc.
func descParams(desc string) int {
	n := 0
	for i := 1; i < len(desc) && desc[i] != ')'; i++ {
		for desc[i] == '[' {
			i++
		}
		if desc[i] == 'L' {
			for i < len(desc) && desc[i] != ';' {
				i++
			}
		}
		n++
	}
	return n
}

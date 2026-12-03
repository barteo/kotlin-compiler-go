// Package facts lets package analysis/ka have package analysis build its
// facts from a check of its own: ka checks a module once, and with
// facts on, analysis's recorder hears the checker too, and analysis's
// builder writes the facts of the checked files (analysis.Result), as
// Analyze does. Package analysis sets the hooks when it is initialized.
package facts

import (
	"github.com/barteo/kotlin-compiler-go/internal/check"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// Recorder is analysis's recorder: what it hears of the checker.
type Recorder interface {
	check.Recorder
	check.OverrideRecorder
	check.AliasRecorder
	check.DeadCodeRecorder
	check.ImportRecorder
}

// Hidden ends the name of a declaration that analysis/ka's plain view
// hides from resolution, as FIR's single module of a multiplatform
// module's fragments hides the members of an actual class that its expect
// class doesn't declare. Graft takes it off the names of the facts'
// symbols.
const Hidden = "$kc$hidden"

var (
	// NewRecorder returns a new analysis recorder.
	NewRecorder func() Recorder
	// Build returns the *analysis.Result of the files lowered from
	// snaps, with provenances provs, which a check reported to rec, with
	// cp the class path the check read. The files skip marks, if it
	// isn't nil, have no facts of their own: only the places of their
	// declarations, which the others' facts name. errs are the errors
	// the check found, which mark what it couldn't resolve.
	Build func(snaps []*psi.Snapshot, files []*syntax.File, provs []*lower.Provenance, rec Recorder, cp *classpath.Path, skip []bool, errs []*syntax.Error) any
	// Graft returns the *analysis.Result dst, which Build returned, with
	// the facts of the snapshots in from taken from src, which Build
	// returned for the same snapshots from another check of them. The
	// symbols those facts name are numbered into dst's: the same symbol
	// of the library, or a declaration of the sources of the same kind
	// and name, as one of dst's is that one, and the others are added. A
	// symbol declared in a file in from is described as src has it.
	Graft func(dst, src any, from map[psi.SnapshotID]bool) any
)

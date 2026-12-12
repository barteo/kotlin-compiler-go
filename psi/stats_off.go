//go:build !psistats

package psi

// statsOn reports whether the engine counts its work (build tag psistats,
// see stats.go). The calls below compile away when it is off.
const statsOn = false

func statRollback(dist int) {}
func statDrop()             {}

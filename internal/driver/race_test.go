//go:build race

package driver

// raceEnabled reports whether the race detector is on; it slows the
// interpreter about tenfold.
const raceEnabled = true

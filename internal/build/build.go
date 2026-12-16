// Package build says which kind of build a binary is. See
// docs/adr/0004-development-builds-keep-their-own-data.md.
package build

// Type is which kind of build a binary is. It is fixed when the binary is
// built; nothing at run time changes it.
type Type int

const (
	// Release is a build meant for use, sharing its data and settings with
	// every other Release build on the machine.
	Release Type = iota
	// Development is a build made while working on Cronos, which keeps its
	// own data and settings apart from any Release build's.
	Development
)

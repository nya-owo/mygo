//go:build !windows

package ui

// EnableD3DCompatibility does nothing on this system: see it on Windows.
func EnableD3DCompatibility() {}

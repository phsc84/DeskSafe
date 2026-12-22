//go:build !windows

package clipboard

// New returns nil: only Windows is supported.
func New() System { return nil }

// History reports whether Windows keeps a clipboard history (Win+V).
func History() bool { return false }

//go:build !windows

package clipboard

// New returns nil: only Windows is supported.
func New() System { return nil }

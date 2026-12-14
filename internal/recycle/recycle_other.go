//go:build !windows

package recycle

// Bin is a stub: only Windows has the Recycle Bin.
type Bin struct{}

// New returns a Bin that recycles nothing.
func New() *Bin { return &Bin{} }

// Close does nothing.
func (*Bin) Close() {}

// Recycle reports ErrUnsupported; the file stays.
func (*Bin) Recycle(string) error { return ErrUnsupported }

// NoBin reports that the folder's drive has a bin, so nothing is ever
// deleted permanently on this platform.
func NoBin(string) (drive string, none bool) { return "", false }

// KeepAwake does nothing.
func KeepAwake() (release func()) { return func() {} }

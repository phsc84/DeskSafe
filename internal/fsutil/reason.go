package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"strings"
)

// Reason is the text of err for the user (SPEC-gui UI-5c). Go's error of a file operation names the operation
// and the paths, often that of a temporary file, and has the system's words; Reason puts what is wrong in
// its place and leaves the rest of the text as it is. It begins in lower case and has no full stop.
func Reason(err error) string {
	var op, cause error
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe) && pe.Err != nil:
		op, cause = pe, pe.Err
	case errors.As(err, &le) && le.Err != nil:
		op, cause = le, le.Err
	default:
		return err.Error()
	}
	return strings.Replace(err.Error(), op.Error(), explain(cause), 1)
}

func explain(cause error) string {
	switch {
	case InUse(cause):
		return "the file is in use by another program"
	case DiskFull(cause):
		return "the disk is full"
	}
	if s := systemReason(cause); s != "" { // before ErrNotExist, which some of them are, too
		return s
	}
	switch {
	case errors.Is(cause, fs.ErrNotExist):
		return "the file no longer exists"
	case errors.Is(cause, fs.ErrPermission): // also when a file that is open would be replaced
		return "access denied: the file or folder is protected or open in another program"
	}
	return strings.TrimSuffix(cause.Error(), ".")
}

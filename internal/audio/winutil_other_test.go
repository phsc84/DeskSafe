//go:build !windows

package audio

import (
	"testing"
	"time"
)

func creationTime(*testing.T, string) time.Time { return time.Time{} }

func lockFile(*testing.T, string) func() { return func() {} }

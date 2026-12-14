package wasmrt

import (
	"runtime"

	"golang.org/x/sys/cpu"
)

// compilerSupported reports whether wazero's compiler engine runs here. wazero
// doesn't export this check, so this follows its internal rule
// (internal/platform.compilerPlatformSupports in v1.12.0): Linux, macOS,
// FreeBSD, NetBSD and Windows on arm64, or amd64 with SSE4.1. Check it again
// on each wazero update (TP-8a). A variable so tests can replace it.
var compilerSupported = func() bool {
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "netbsd", "windows":
		switch runtime.GOARCH {
		case "arm64":
			return true
		case "amd64":
			return cpu.X86.HasSSE41
		}
	}
	return false
}

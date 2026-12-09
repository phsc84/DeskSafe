package ghostscript

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// TestChecksum: the embedded module is the released one (TP-6).
func TestChecksum(t *testing.T) {
	fields := strings.Fields(sums)
	if len(fields) != 2 || fields[1] != "ghostscript.wasm" {
		t.Fatalf("unexpected SHA256SUMS: %q", sums)
	}
	sum := sha256.Sum256(Wasm)
	if got := hex.EncodeToString(sum[:]); got != fields[0] {
		t.Fatalf("ghostscript.wasm has SHA-256 %s, SHA256SUMS says %s", got, fields[0])
	}
	if !strings.Contains(Version, "upstream:") {
		t.Fatalf("VERSION looks wrong: %q", Version)
	}
}

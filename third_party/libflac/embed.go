// Package libflac embeds libflac.wasm, built from DeskSafe's own fork
// (docs/SPEC-thirdparty.md TP-5). Update with third_party/update.sh.
package libflac

import _ "embed"

// Wasm is the module. VERSION and SHA256SUMS come with it from the fork's
// release; the test checks that they match.
//
//go:embed libflac.wasm
var Wasm []byte

// Version describes upstream version, fork commit and toolchain.
//
//go:embed VERSION
var Version string

//go:embed SHA256SUMS
var sums string

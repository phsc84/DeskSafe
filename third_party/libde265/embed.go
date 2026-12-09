// Package libde265 embeds libde265.wasm, built from DeskSafe's own fork
// (docs/SPEC-thirdparty.md TP-5). Update with third_party/update.sh.
package libde265

import _ "embed"

// Wasm is the module. VERSION and SHA256SUMS come with it from the fork's
// release; the test checks that they match.
//
//go:embed libde265.wasm
var Wasm []byte

// Version describes upstream version, fork commit and toolchain.
//
//go:embed VERSION
var Version string

//go:embed SHA256SUMS
var sums string

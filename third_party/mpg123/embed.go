// Package mpg123 embeds mpg123.wasm, built from DeskSafe's own fork
// (docs/SPEC-thirdparty.md TP-5). Update with third_party/update.sh.
package mpg123

import _ "embed"

// Wasm is the module. VERSION and SHA256SUMS come with it from the fork's
// release; the test checks that they match.
//
//go:embed mpg123.wasm
var Wasm []byte

// Version describes upstream version, fork commit and toolchain.
//
//go:embed VERSION
var Version string

//go:embed SHA256SUMS
var sums string

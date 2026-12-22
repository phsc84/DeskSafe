// Package web holds the web interface (SPEC-webui section 6): plain HTML,
// CSS and JavaScript modules, embedded as they are, without a build step.
package web

import "embed"

// Assets is the interface served by internal/server.
//
// passwords holds two files made by cmd/passview/build; without them the
// viewer says that it isn't included (SPEC-passwords PW-5).
//
//go:embed index.html css js passwords.html passwords
var Assets embed.FS

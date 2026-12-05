// Package web holds the web interface (SPEC-webui section 6): plain HTML,
// CSS and JavaScript modules, embedded as they are, without a build step.
package web

import "embed"

// Assets is the interface served by internal/server.
//
//go:embed index.html css js
var Assets embed.FS

package web

import "embed"

// Dist is populated by `npm run build` before the Go binary is compiled.
//
//go:embed all:dist
var Dist embed.FS

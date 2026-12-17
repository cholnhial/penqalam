// Package web holds the frontend. `npm run build` writes the app to dist/, which is compiled
// into the Go binary. dist/.gitkeep is committed so the package builds before the first
// frontend build (the server then serves an empty site).
package web

import "embed"

//go:embed all:dist
var Dist embed.FS

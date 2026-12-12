// Package public embeds the built web UI (web/ → public/dist by `make web`).
// The bundle is committed, so `go build` needs no Node; CI checks it matches web/src.
package public

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the UI files, rooted at dist/.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist is embedded at build time; this cannot fail
	}
	return sub
}

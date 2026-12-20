// Package webui embeds the built frontend assets served by the API binary.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawFS embed.FS

// FS returns the embedded dist filesystem rooted at its contents.
func FS() fs.FS {
	sub, err := fs.Sub(rawFS, "dist")
	if err != nil {
		return nil
	}
	return sub
}

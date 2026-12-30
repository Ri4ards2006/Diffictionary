// Package web embeds the user interface.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

// Static holds index.html and everything next to it.
var Static = func() fs.FS {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return sub
}()

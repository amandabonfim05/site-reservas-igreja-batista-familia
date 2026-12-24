package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var arquivos embed.FS

func Site() fs.FS {
	s, err := fs.Sub(arquivos, "dist")
	if err != nil {
		panic(err)
	}
	return s
}

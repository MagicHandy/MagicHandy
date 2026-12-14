// Package web embeds the static single-page application built by Vite into
// web/dist. The React frontend (docs/decisions/0009-react-frontend.md) is a
// build-time dependency only — Node/npm/Vite build the assets, and this Go
// binary serves the committed embedded output at runtime with no Node process.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist assets/silero-9e2449e1.onnx assets/silero-LICENSE.txt
var assets embed.FS

// FS returns the embedded browser UI filesystem rooted at the built output.
func FS() fs.FS {
	sub, err := fs.Sub(assets, "dist")
	if err != nil {
		panic("web: embedded dist is missing; run `npm run build` in web/: " + err.Error())
	}
	return browserFiles{sub}
}

// The pinned model lives once outside Vite's generated tree. Serve it under
// the same path in development and in the embedded application.
type browserFiles struct{ fs.FS }

func (files browserFiles) Open(name string) (fs.File, error) {
	switch name {
	case "assets/silero-9e2449e1.onnx", "assets/silero-LICENSE.txt":
		return assets.Open(name)
	default:
		return files.FS.Open(name)
	}
}

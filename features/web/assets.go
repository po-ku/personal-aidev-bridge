package main

import (
	"embed"
	"io/fs"
)

// distEmbed holds the Vite build output. The "all:" prefix includes dot files,
// so the placeholder dist/.gitkeep keeps the pattern valid when the frontend is not built.
//
//go:embed all:web/dist
var distEmbed embed.FS

// distFS returns the embedded files rooted at web/dist.
func distFS() (fs.FS, error) { return fs.Sub(distEmbed, "web/dist") }

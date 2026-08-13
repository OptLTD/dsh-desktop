package embed

import (
	"embed"
	"io/fs"
)

// FrontendDist holds the splash page for the desktop app.
//
//go:embed all:frontend
var FrontendDist embed.FS

// AppIconPNG is the Dock / taskbar icon.
//
//go:embed icons/appicon.png
var AppIconPNG []byte

// ScriptsFS holds platform install scripts (Node.js and @deepseek-ai/dsh).
//
//go:embed all:scripts
var ScriptsFS embed.FS

func GetFrontendDist() (fs.FS, error) {
	return fs.Sub(FrontendDist, "frontend")
}

func GetScript(name string) ([]byte, error) {
	return ScriptsFS.ReadFile("scripts/" + name)
}

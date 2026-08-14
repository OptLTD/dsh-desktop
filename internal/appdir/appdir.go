package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const appName = "DSH Desktop"

// Path returns the persistent data directory for the desktop app.
func Path() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", appName)
	case "windows":
		if base := os.Getenv("APPDATA"); base != "" {
			return filepath.Join(base, appName)
		}
		return filepath.Join(home, "AppData", "Roaming", appName)
	default:
		if base := os.Getenv("XDG_CONFIG_HOME"); base != "" {
			return filepath.Join(base, "dsh-desktop")
		}
		return filepath.Join(home, ".config", "dsh-desktop")
	}
}

// Ensure creates the data directory layout used at runtime.
func Ensure() error {
	root := Path()
	for _, sub := range []string{"workspace", "npm-cache", "install-scripts", "runtime", "runtime/dsh", "runtime/node"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func Workspace() string      { return filepath.Join(Path(), "workspace") }
func NPMCache() string       { return filepath.Join(Path(), "npm-cache") }
func InstallScripts() string { return filepath.Join(Path(), "install-scripts") }

// PackageHome is the user-local prefix where @deepseek-ai/dsh is npm-installed.
func PackageHome() string { return filepath.Join(Path(), "runtime", "dsh") }

// NodeHome is the user-local Node.js prefix installed by this app.
// It must not share %LOCALAPPDATA%\Programs\nodejs with the official installer:
// that folder often has node.exe but a broken npm (missing npm-cli.js).
func NodeHome() string {
	return filepath.Join(Path(), "runtime", "node")
}

// NodeBinDir is the directory that should be on PATH after a local Node install.
func NodeBinDir() string {
	home := NodeHome()
	if runtime.GOOS == "windows" {
		return home
	}
	return filepath.Join(home, "bin")
}

const (
	MirrorMainland   = "mainland"
	MirrorStandard   = "standard"
	RegistryMainland = "https://mirrors.huaweicloud.com/repository/npm"
	RegistryStandard = "https://registry.npmjs.org"
)

func mirrorModeFile() string {
	return filepath.Join(Path(), "mirror-mode")
}

// NormalizeMirror returns mainland or standard (default mainland, same as mac-js-npx.sh).
func NormalizeMirror(mode string) string {
	if strings.TrimSpace(mode) == MirrorStandard {
		return MirrorStandard
	}
	return MirrorMainland
}

// LoadMirrorMode is the last chosen Node/npm mirror (mainland = Huawei Cloud first).
func LoadMirrorMode() string {
	b, err := os.ReadFile(mirrorModeFile())
	if err != nil {
		return MirrorMainland
	}
	return NormalizeMirror(string(b))
}

func SaveMirrorMode(mode string) error {
	if err := Ensure(); err != nil {
		return err
	}
	return os.WriteFile(mirrorModeFile(), []byte(NormalizeMirror(mode)+"\n"), 0o644)
}

// NPMRegistry is the npm registry URL used by the install script and npx.
func NPMRegistry(mode string) string {
	if NormalizeMirror(mode) == MirrorStandard {
		return RegistryStandard
	}
	return RegistryMainland
}

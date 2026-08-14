//go:build windows

package runtime

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func registryPATH() string {
	machine := readRegPATH(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`)
	user := readRegPATH(registry.CURRENT_USER, `Environment`)
	return mergePATH(machine, user)
}

func readRegPATH(root registry.Key, path string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Path")
	if err != nil {
		return ""
	}
	return v
}

func isIgnoredPath(path string) bool {
	lower := strings.ToLower(filepath.Clean(path))
	return strings.Contains(lower, `\windowsapps\`)
}

func loginShellPATH() string { return "" }

func knownWindowsShims(name string) []string {
	dirs := knownPathDirs()
	out := make([]string, 0, len(dirs)*2)
	for _, d := range dirs {
		out = append(out,
			filepath.Join(d, name+".cmd"),
			filepath.Join(d, name+".exe"),
		)
	}
	local := os.Getenv("LOCALAPPDATA")
	for _, d := range []string{`C:\Program Files\nodejs`, filepath.Join(local, "Programs", "nodejs")} {
		if d == "" || strings.HasSuffix(d, string(filepath.Separator)+"nodejs") && local == "" {
			continue
		}
		out = append(out,
			filepath.Join(d, name+".cmd"),
			filepath.Join(d, name+".exe"),
		)
	}
	return out
}

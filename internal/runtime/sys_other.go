//go:build !windows

package runtime

func registryPATH() string { return "" }

func isIgnoredPath(path string) bool {
	_ = path
	return false
}

func knownWindowsShims(name string) []string {
	_ = name
	return nil
}

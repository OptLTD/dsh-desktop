package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/OptLTD/dsh-desktop/internal/appdir"
	"github.com/OptLTD/dsh-desktop/internal/executil"
)

// Binary describes a detected executable.
type Binary struct {
	Found   bool   `json:"found"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

// Info is the Node/npm/npx detection result.
type Info struct {
	Node       Binary `json:"node"`
	Npm        Binary `json:"npm"`
	Npx        Binary `json:"npx"`
	OS         string `json:"os"`
	Satisfies  bool   `json:"satisfies"`
	Installing bool   `json:"installing"`
}

// Detect locates Node.js tooling and checks the DSH engine constraint:
// Node ^22.19.0 || >=24.0.0 (Node 23 is not accepted).
func Detect() Info {
	RefreshPATH()
	info := Info{
		Node: detectBinary([]string{"node"}),
		Npm:  detectBinary([]string{"npm"}),
		Npx:  detectBinary([]string{"npx"}),
		OS:   goruntime.GOOS,
	}
	if info.Node.Found {
		maj, min, pat, ok := ParseNodeVersion(info.Node.Version)
		info.Satisfies = ok && SatisfiesDSH(maj, min, pat)
		if dir := filepath.Dir(info.Node.Path); info.Npm.Path == "" || !shimLayoutOK(info.Npm.Path, "npm") {
			if npm, ok := probeShim(dir, "npm"); ok {
				info.Npm = npm
			}
		}
		if dir := filepath.Dir(info.Node.Path); info.Npx.Path == "" || !shimLayoutOK(info.Npx.Path, "npx") {
			if npx, ok := probeShim(dir, "npx"); ok {
				info.Npx = npx
			}
		}
	}
	if !shimLayoutOK(info.Npm.Path, "npm") {
		info.Npm = Binary{}
	}
	if !shimLayoutOK(info.Npx.Path, "npx") {
		info.Npx = Binary{}
	}
	if info.Node.Found && info.Npm.Found && info.Satisfies {
		return info
	}
	if portable, ok := probeComplete(appdir.NodeBinDir()); ok {
		return portable
	}
	return info
}

func probeComplete(dir string) (Info, bool) {
	info := Info{OS: goruntime.GOOS}
	if dir == "" {
		return info, false
	}
	nodeName := "node"
	if goruntime.GOOS == "windows" {
		nodeName = "node.exe"
	}
	nodePath := filepath.Join(dir, nodeName)
	st, err := os.Stat(nodePath)
	if err != nil || st.IsDir() {
		return info, false
	}
	ver := probeVersion(nodePath)
	if ver == "" {
		return info, false
	}
	maj, min, pat, ok := ParseNodeVersion(ver)
	if !ok || !SatisfiesDSH(maj, min, pat) {
		return info, false
	}
	npm, npmOK := probeShim(dir, "npm")
	if !npmOK {
		return info, false
	}
	info.Node = Binary{Found: true, Path: nodePath, Version: ver}
	info.Npm = npm
	info.Satisfies = true
	if npx, ok := probeShim(dir, "npx"); ok {
		info.Npx = npx
	}
	return info, true
}

func probeShim(dir, name string) (Binary, bool) {
	path := filepath.Join(dir, name)
	if goruntime.GOOS == "windows" {
		path = filepath.Join(dir, name+".cmd")
	}
	if !shimLayoutOK(path, name) {
		return Binary{}, false
	}
	ver := probeVersion(path)
	if ver == "" {
		return Binary{}, false
	}
	return Binary{Found: true, Path: path, Version: ver}, true
}

func shimLayoutOK(path, name string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if goruntime.GOOS != "windows" {
		return true
	}
	cli := "npm-cli.js"
	if name == "npx" {
		cli = "npx-cli.js"
	}
	_, err = os.Stat(filepath.Join(filepath.Dir(path), "node_modules", "npm", "bin", cli))
	return err == nil
}

func detectBinary(names []string) Binary {
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if isIgnoredPath(path) {
			continue
		}
		if (name == "npm" || name == "npx") && !shimLayoutOK(path, name) {
			continue
		}
		ver := probeVersion(path)
		if ver == "" {
			continue
		}
		return Binary{Found: true, Path: path, Version: ver}
	}
	for _, name := range names {
		for _, cand := range knownCandidates(name) {
			st, err := os.Stat(cand)
			if err != nil || st.IsDir() {
				continue
			}
			if isIgnoredPath(cand) {
				continue
			}
			if (name == "npm" || name == "npx") && !shimLayoutOK(cand, name) {
				continue
			}
			ver := probeVersion(cand)
			if ver == "" {
				continue
			}
			return Binary{Found: true, Path: cand, Version: ver}
		}
	}
	return Binary{}
}

func probeVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	executil.HideConsole(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		cmd = exec.CommandContext(ctx, path, "-v")
		executil.HideConsole(cmd)
		out, err = cmd.CombinedOutput()
		if err != nil {
			return ""
		}
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.TrimSpace(line)
}

// ParseNodeVersion extracts major.minor.patch from strings like "v22.19.0".
func ParseNodeVersion(s string) (major, minor, patch int, ok bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if fields := strings.Fields(s); len(fields) > 0 {
		s = fields[0]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 1 {
		return 0, 0, 0, false
	}
	major, err := strconv.Atoi(digits(parts[0]))
	if err != nil {
		return 0, 0, 0, false
	}
	if len(parts) > 1 {
		minor, _ = strconv.Atoi(digits(parts[1]))
	}
	if len(parts) > 2 {
		patch, _ = strconv.Atoi(digits(parts[2]))
	}
	return major, minor, patch, true
}

func digits(s string) string {
	out := strings.Builder{}
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		out.WriteRune(r)
	}
	return out.String()
}

// SatisfiesDSH reports whether a Node version matches ^22.19.0 || >=24.0.0.
func SatisfiesDSH(major, minor, patch int) bool {
	if major >= 24 {
		return true
	}
	if major == 22 && (minor > 19 || (minor == 19 && patch >= 0)) {
		return true
	}
	return false
}

func knownCandidates(name string) []string {
	exe := name
	if goruntime.GOOS == "windows" {
		if name == "npm" || name == "npx" {
			return knownWindowsShims(name)
		}
		exe = name + ".exe"
	}
	dirs := knownPathDirs()
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, filepath.Join(d, exe))
	}
	return out
}

func knownPathDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := []string{
		appdir.NodeBinDir(),
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".asdf", "shims"),
		filepath.Join(home, ".nodenv", "shims"),
		filepath.Join(home, ".fnm", "aliases", "default", "bin"),
		filepath.Join(home, ".local", "share", "fnm", "aliases", "default", "bin"),
	}
	if nvm, err := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin")); err == nil {
		dirs = append(dirs, nvm...)
	}
	if goruntime.GOOS == "darwin" {
		dirs = append(dirs, "/usr/local/bin", "/opt/homebrew/bin", "/usr/local/nodejs/bin")
	}
	if goruntime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "Programs", "nodejs"))
		}
		dirs = append(dirs,
			`C:\Program Files\nodejs`,
			`C:\Program Files (x86)\nodejs`,
		)
	}
	existing := make([]string, 0, len(dirs))
	seen := map[string]bool{}
	for _, d := range dirs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			existing = append(existing, d)
		}
	}
	return existing
}

// RefreshPATH imports the user's login-shell environment (once), then merges
// well-known Node locations and the portable install into PATH.
func RefreshPATH() {
	EnsureUserEnv()
	parts := []string{os.Getenv("PATH"), darwinLaunchctlPATH(), darwinPathHelperPATH(), registryPATH()}
	parts = append(parts, knownPathDirs()...)
	parts = append(parts, appdir.NodeBinDir())
	merged := mergePATH(parts...)
	if merged != "" {
		_ = os.Setenv("PATH", merged)
		_ = os.Setenv("Path", merged)
	}
}

func mergePATH(parts ...string) string {
	sep := string(os.PathListSeparator)
	seen := map[string]bool{}
	out := make([]string, 0, 32)
	for _, part := range parts {
		for _, entry := range strings.Split(part, sep) {
			entry = strings.TrimSpace(entry)
			if entry == "" || entry == "." {
				continue
			}
			key := entry
			if goruntime.GOOS == "windows" {
				key = strings.ToLower(entry)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, entry)
		}
	}
	return strings.Join(out, sep)
}

func VersionHint(info Info) string {
	if !info.Node.Found {
		return "未检测到 Node.js"
	}
	if !info.Satisfies {
		return fmt.Sprintf("当前 Node %s 过低，DeepSeek Harness 需要 22.19+ 或 24+", info.Node.Version)
	}
	if !info.Npm.Found {
		return "检测到 Node.js，但 npm 不完整或已损坏，请重新安装"
	}
	return ""
}

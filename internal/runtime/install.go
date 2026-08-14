package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sync"

	emb "github.com/OptLTD/dsh-desktop/embed"
	"github.com/OptLTD/dsh-desktop/internal/appdir"
	"github.com/OptLTD/dsh-desktop/internal/executil"
)

var installMu sync.Mutex
var installing bool

// Installing reports whether a Node install is currently running.
func Installing() bool {
	installMu.Lock()
	defer installMu.Unlock()
	return installing
}

// ExtractScript writes an embedded script into the app data dir and returns its path.
func ExtractScript(name string) (string, error) {
	dir := appdir.InstallScripts()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	bin, err := emb.GetScript(name)
	if err != nil || len(bin) == 0 {
		return "", fmt.Errorf("script not found: %s", name)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, bin, 0o755); err != nil {
		return "", err
	}
	return path, nil
}

// InstallNode starts the platform Node.js installer in the background.
// mode is "mainland" (Huawei Cloud first) or "standard" (nodejs.org first).
func InstallNode(mode string) error {
	if mode == "" {
		mode = "mainland"
	}
	if mode != "mainland" && mode != "standard" {
		return fmt.Errorf("invalid install mode %q", mode)
	}
	_ = appdir.SaveMirrorMode(mode)

	installMu.Lock()
	if installing {
		installMu.Unlock()
		return fmt.Errorf("installation already running")
	}
	installing = true
	installMu.Unlock()

	scriptName, cmdName, argFn, err := nodeInstallCmd(mode)
	if err != nil {
		clearInstalling()
		return err
	}
	scriptPath, err := ExtractScript(scriptName)
	if err != nil {
		clearInstalling()
		return err
	}

	logPath := scriptPath + ".log"
	logFile, err := os.Create(logPath)
	if err != nil {
		clearInstalling()
		return err
	}

	c := exec.Command(cmdName, argFn(scriptPath)...)
	c.Dir = appdir.InstallScripts()
	c.Stdout = logFile
	c.Stderr = logFile
	c.Env = append(os.Environ(),
		"DSH_NODE_HOME="+appdir.NodeHome(),
	)
	executil.HideConsole(c)
	if err := c.Start(); err != nil {
		_ = logFile.Close()
		clearInstalling()
		return fmt.Errorf("start installer: %w", err)
	}

	go func() {
		defer logFile.Close()
		_ = c.Wait()
		RefreshPATH()
		clearInstalling()
	}()
	return nil
}

func clearInstalling() {
	installMu.Lock()
	installing = false
	installMu.Unlock()
}

func nodeInstallCmd(mode string) (scriptName, cmd string, args func(scriptPath string) []string, err error) {
	switch goruntime.GOOS {
	case "windows":
		return "win-js-npx.ps1", "powershell.exe", func(scriptPath string) []string {
			return []string{
				"-NoProfile",
				"-NonInteractive",
				"-WindowStyle", "Hidden",
				"-ExecutionPolicy", "Bypass",
				"-File", scriptPath,
				"-mode", mode,
			}
		}, nil
	case "darwin", "linux":
		return "mac-js-npx.sh", "sh", func(scriptPath string) []string {
			return []string{scriptPath, mode}
		}, nil
	default:
		return "", "", nil, fmt.Errorf("unsupported os: %s", goruntime.GOOS)
	}
}

// InstallLog returns the tail of the most recent installer log, if any.
func InstallLog() string {
	p := filepath.Join(appdir.InstallScripts(), "mac-js-npx.sh.log")
	if goruntime.GOOS == "windows" {
		p = filepath.Join(appdir.InstallScripts(), "win-js-npx.ps1.log")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	s := string(b)
	if len(s) > 8000 {
		return s[len(s)-8000:]
	}
	return s
}

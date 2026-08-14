package runtime

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/OptLTD/dsh-desktop/internal/executil"
)

var (
	fixVarsOnce sync.Once
	ansiEscape  = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	pathAssign  = regexp.MustCompile(`PATH="([^"]+)"`)
)

// EnsureUserEnv imports the user's login-shell environment once so a GUI .app
// sees the same PATH / NVM_DIR / Homebrew vars as a terminal session.
func EnsureUserEnv() {
	fixVarsOnce.Do(func() {
		_ = FixVars(nil)
	})
}

// FixVars loads environment variables from a login shell and sets them into
// the current process. If vars is empty, all variables are imported.
// Adapted from swiflow-app/app/start/envfix.go.
func FixVars(vars []string) error {
	if goruntime.GOOS == "windows" {
		return nil
	}

	defaultShell := "/bin/sh"
	if goruntime.GOOS == "darwin" {
		defaultShell = "/bin/zsh"
	}
	shell := os.Getenv("SHELL")
	if strings.TrimSpace(shell) == "" {
		shell = defaultShell
	}

	delim := "_SHELL_ENV_DELIMITER_"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-lc",
		"echo -n '"+delim+"'; env; echo -n '"+delim+"'; exit",
	)
	cmd.Env = append(os.Environ(), "DISABLE_AUTO_UPDATE=true")
	executil.HideConsole(cmd)
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		cmd.Dir = home
	}

	out, err := cmd.Output()
	if err != nil {
		return err
	}

	stdout := string(out)
	parts := strings.Split(stdout, delim)
	if len(parts) < 3 {
		return errors.New("invalid shell output: delimiter not found")
	}
	clean := stripANSI(parts[1])

	wantAll := len(vars) == 0
	wanted := map[string]struct{}{}
	for _, v := range vars {
		if v != "" {
			wanted[v] = struct{}{}
		}
	}

	for _, line := range strings.Split(clean, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key, val := kv[0], kv[1]
		if wantAll {
			_ = os.Setenv(key, val)
			continue
		}
		if _, ok := wanted[key]; ok {
			_ = os.Setenv(key, val)
		}
	}
	return nil
}

func stripANSI(s string) string {
	return ansiEscape.ReplaceAllString(s, "")
}

func darwinLaunchctlPATH() string {
	if goruntime.GOOS != "darwin" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "launchctl", "getenv", "PATH").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func darwinPathHelperPATH() string {
	if goruntime.GOOS != "darwin" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/libexec/path_helper", "-s").Output()
	if err != nil {
		return ""
	}
	m := pathAssign.FindStringSubmatch(string(out))
	if len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

package dsh

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/OptLTD/dsh-desktop/internal/appdir"
	"github.com/OptLTD/dsh-desktop/internal/executil"
	"github.com/OptLTD/dsh-desktop/internal/httpx"
	noderuntime "github.com/OptLTD/dsh-desktop/internal/runtime"
)

const (
	DefaultURL  = "http://127.0.0.1:3080"
	DefaultHost = "127.0.0.1"
	DefaultPort = "3080"
)

// Process manages the DeepSeek Harness sidecar.
type Process struct {
	mu          sync.Mutex
	cmd         *exec.Cmd
	startedByUs bool
	logBuf      *logBuffer
}

func New() *Process {
	return &Process{logBuf: newLogBuffer(500)}
}

func (p *Process) Logs() string {
	return p.logBuf.String()
}

func (p *Process) AppendLog(line string) {
	p.logBuf.Append(line)
}

// Ready reports whether the DSH web UI is responding (proxy-free).
func Ready() bool {
	client := httpx.DirectClient(800 * time.Millisecond)
	resp, err := client.Get(DefaultURL + "/")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode > 0
}

// Start launches dsh web unless the server is already up.
// Returns (alreadyRunning, error).
func (p *Process) Start(info noderuntime.Info) (already bool, err error) {
	if Ready() {
		p.AppendLog("检测到 127.0.0.1:3080 已在运行，直接打开。")
		return true, nil
	}
	if !info.Npm.Found {
		return false, fmt.Errorf("npm 不可用")
	}

	p.mu.Lock()
	if p.cmd != nil && p.cmd.Process != nil {
		p.mu.Unlock()
		return false, nil
	}
	p.mu.Unlock()

	if err := appdir.Ensure(); err != nil {
		return false, err
	}

	cmd, how, err := buildCommand()
	if err != nil {
		return false, err
	}
	cmd.Dir = appdir.Workspace()
	cmd.Env = childEnv(info)
	executil.PrepareChild(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return false, err
	}

	p.AppendLog("启动: " + how)
	p.AppendLog("npm 源: " + appdir.NPMRegistry(appdir.LoadMirrorMode()))
	p.AppendLog("安装目录: " + appdir.PackageHome())
	p.AppendLog("首次会由脚本安装 @deepseek-ai/dsh，可能需要几分钟，请稍候…")
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("start dsh: %w", err)
	}

	p.mu.Lock()
	p.cmd = cmd
	p.startedByUs = true
	p.mu.Unlock()

	go p.scan(stdout)
	go p.scan(stderr)
	go func() {
		err := cmd.Wait()
		p.mu.Lock()
		if p.cmd == cmd {
			p.cmd = nil
		}
		p.mu.Unlock()
		if err != nil {
			p.AppendLog("dsh 进程退出: " + err.Error())
		} else {
			p.AppendLog("dsh 进程已退出")
		}
	}()
	return false, nil
}

func (p *Process) scan(r io.Reader) {
	buf := make([]byte, 4096)
	var line strings.Builder
	flush := func() {
		s := strings.TrimSpace(line.String())
		line.Reset()
		if s != "" {
			p.AppendLog(s)
		}
	}
	for {
		n, err := r.Read(buf)
		for _, b := range buf[:n] {
			if b == '\n' || b == '\r' {
				flush()
				continue
			}
			if line.Len() < 2000 {
				line.WriteByte(b)
			}
		}
		if err != nil {
			flush()
			return
		}
	}
}

// Stop kills the sidecar only if this app started it.
func (p *Process) Stop() {
	p.mu.Lock()
	cmd := p.cmd
	ours := p.startedByUs
	p.cmd = nil
	p.startedByUs = false
	p.mu.Unlock()
	if !ours || cmd == nil {
		return
	}
	p.AppendLog("正在停止 DeepSeek Harness…")
	executil.KillTree(cmd)
}

func (p *Process) Alive() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cmd != nil && p.cmd.Process != nil
}

func buildCommand() (*exec.Cmd, string, error) {
	mode := appdir.LoadMirrorMode()
	switch goruntime.GOOS {
	case "windows":
		script, err := noderuntime.ExtractScript("win-dsh.ps1")
		if err != nil {
			return nil, "", err
		}
		args := []string{
			"-NoProfile",
			"-NonInteractive",
			"-WindowStyle", "Hidden",
			"-ExecutionPolicy", "Bypass",
			"-File", script,
			"-mode", mode,
			"-action", "web",
		}
		cmd := exec.Command("powershell.exe", args...)
		return cmd, "powershell " + script + " -mode " + mode + " -action web", nil
	default:
		script, err := noderuntime.ExtractScript("mac-dsh.sh")
		if err != nil {
			return nil, "", err
		}
		cmd := exec.Command("sh", script, mode, "web")
		return cmd, "sh " + script + " " + mode + " web", nil
	}
}

func childEnv(info noderuntime.Info) []string {
	env := os.Environ()
	if info.Node.Path != "" {
		env = prependPATH(env, filepath.Dir(info.Node.Path))
	}
	env = prependPATH(env, appdir.NodeBinDir())
	registry := appdir.NPMRegistry(appdir.LoadMirrorMode())
	env = append(env,
		"DSH_HOME="+appdir.Path(),
		"DSH_PKG_HOME="+appdir.PackageHome(),
		"DSH_NODE_HOME="+appdir.NodeHome(),
		"DSH_WORKSPACE="+appdir.Workspace(),
		"NPM_CONFIG_CACHE="+appdir.NPMCache(),
		"npm_config_cache="+appdir.NPMCache(),
		"npm_config_registry="+registry,
		"NPM_CONFIG_REGISTRY="+registry,
	)
	return env
}

func prependPATH(env []string, dir string) []string {
	if dir == "" {
		return env
	}
	sep := string(os.PathListSeparator)
	found := false
	for i, kv := range env {
		key, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if key != "PATH" && key != "Path" {
			continue
		}
		found = true
		env[i] = key + "=" + dir + sep + val
	}
	if !found {
		env = append(env, "PATH="+dir)
	}
	return env
}

// WaitReady polls until the web UI responds, the sidecar exits, or abort is closed.
func WaitReady(alive func() bool, abort <-chan struct{}, logf func(string), snapshot func() string) (ready bool) {
	start := time.Now()
	lastHint := start
	for {
		if Ready() {
			return true
		}
		if alive != nil && !alive() {
			return false
		}
		if logf != nil && time.Since(lastHint) >= 8*time.Second {
			logf(waitHint(int(time.Since(start).Seconds()), snapshot))
			lastHint = time.Now()
		}
		select {
		case <-abort:
			return false
		case <-time.After(400 * time.Millisecond):
		}
	}
}

func waitHint(seconds int, snapshot func() string) string {
	logs := ""
	if snapshot != nil {
		logs = snapshot()
	}
	switch {
	case strings.Contains(logs, "Starting:"):
		return fmt.Sprintf("dsh web 已拉起，仍在等待 http://127.0.0.1:3080 …已等待 %d 秒", seconds)
	case strings.Contains(logs, "http fetch") || strings.Contains(logs, "Installing"):
		return fmt.Sprintf("仍在安装 npm 依赖（缓存校验后还要解压，这段几乎没有新日志）…已等待 %d 秒", seconds)
	default:
		return fmt.Sprintf("正在准备 DeepSeek Harness…已等待 %d 秒", seconds)
	}
}

type logBuffer struct {
	mu    sync.Mutex
	lines []string
	max   int
}

func newLogBuffer(max int) *logBuffer {
	return &logBuffer{max: max}
}

func (b *logBuffer) Append(line string) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, line)
	if len(b.lines) > b.max {
		b.lines = b.lines[len(b.lines)-b.max:]
	}
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.lines, "\n")
}

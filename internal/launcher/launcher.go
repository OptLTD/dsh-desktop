package launcher

import (
	"sync"
	"time"

	"github.com/OptLTD/dsh-desktop/internal/appdir"
	"github.com/OptLTD/dsh-desktop/internal/dsh"
	noderuntime "github.com/OptLTD/dsh-desktop/internal/runtime"
)

type Phase string

const (
	PhaseDetecting   Phase = "detecting"
	PhaseNeedInstall Phase = "need_install"
	PhaseInstalling  Phase = "installing"
	PhaseStarting    Phase = "starting"
	PhaseReady       Phase = "ready"
	PhaseError       Phase = "error"
)

type Status struct {
	Phase    Phase            `json:"phase"`
	URL      string           `json:"url"`
	Error    string           `json:"error"`
	Logs     string           `json:"logs"`
	Mirror   string           `json:"mirror"`
	FirstRun bool             `json:"firstRun"`
	Runtime  noderuntime.Info `json:"runtime"`
}

type Launcher struct {
	mu             sync.Mutex
	phase          Phase
	errMsg         string
	proc           *dsh.Process
	onReady        func(url string)
	stop           chan struct{}
	once           sync.Once
	cachedRuntime  noderuntime.Info
	runtimeAt      time.Time
	firstRunSticky bool
}

func New() *Launcher {
	return &Launcher{
		phase: PhaseDetecting,
		proc:  dsh.New(),
		stop:  make(chan struct{}),
	}
}

func (l *Launcher) OnReady(fn func(url string)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.onReady = fn
}

func (l *Launcher) Status() Status {
	info := l.detectRuntime(false)
	l.mu.Lock()
	phase := l.phase
	errMsg := l.errMsg
	l.mu.Unlock()
	if info.Installing && phase != PhaseReady && phase != PhaseStarting {
		phase = PhaseInstalling
	}
	firstRun := !dsh.Installed() || phase == PhaseInstalling || phase == PhaseNeedInstall || info.Installing
	l.mu.Lock()
	if l.firstRunSticky {
		firstRun = true
	}
	l.mu.Unlock()
	logs := ""
	if firstRun || phase == PhaseError {
		logs = l.proc.Logs()
		if installLog := noderuntime.InstallLog(); installLog != "" && (phase == PhaseInstalling || phase == PhaseNeedInstall) {
			if logs != "" {
				logs = installLog + "\n" + logs
			} else {
				logs = installLog
			}
		}
	}
	return Status{
		Phase:    phase,
		URL:      dsh.DefaultURL,
		Error:    errMsg,
		Logs:     logs,
		Mirror:   appdir.LoadMirrorMode(),
		FirstRun: firstRun,
		Runtime:  info,
	}
}

func (l *Launcher) detectRuntime(force bool) noderuntime.Info {
	l.mu.Lock()
	phase := l.phase
	cached := l.cachedRuntime
	at := l.runtimeAt
	l.mu.Unlock()

	reuse := !force && cached.Node.Path != "" && (phase == PhaseStarting || phase == PhaseReady || time.Since(at) < 1500*time.Millisecond)
	if reuse {
		cached.Installing = noderuntime.Installing()
		return cached
	}

	info := noderuntime.Detect()
	info.Installing = noderuntime.Installing()
	l.mu.Lock()
	l.cachedRuntime = info
	l.runtimeAt = time.Now()
	l.mu.Unlock()
	return info
}

func (l *Launcher) SetMirror(mode string) {
	_ = appdir.SaveMirrorMode(mode)
}

func (l *Launcher) InstallNode(mode string) error {
	l.setPhase(PhaseInstalling, "")
	return noderuntime.InstallNode(mode)
}

func (l *Launcher) Retry() {
	l.mu.Lock()
	if l.phase == PhaseReady {
		l.mu.Unlock()
		return
	}
	l.phase = PhaseDetecting
	l.errMsg = ""
	l.runtimeAt = time.Time{}
	l.firstRunSticky = false
	l.mu.Unlock()
}

func (l *Launcher) Stop() {
	l.once.Do(func() { close(l.stop) })
	l.proc.Stop()
}

// ConfirmQuit reports whether closing the window should ask before quitting
// (DSH is starting or already showing).
func (l *Launcher) ConfirmQuit() bool {
	l.mu.Lock()
	phase := l.phase
	l.mu.Unlock()
	return phase == PhaseReady || phase == PhaseStarting || l.proc.Alive()
}

// OwnsSidecar reports whether this app started the dsh process (so quit will stop it).
func (l *Launcher) OwnsSidecar() bool {
	return l.proc.Alive()
}

func (l *Launcher) setPhase(p Phase, errMsg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == PhaseReady && p != PhaseReady {
		return
	}
	l.phase = p
	l.errMsg = errMsg
}

// Run is the background state machine. Call it in a goroutine after the window exists.
func (l *Launcher) Run() {
	for {
		select {
		case <-l.stop:
			return
		default:
		}

		st := l.Status()
		if st.Phase == PhaseReady {
			return
		}

		info := st.Runtime
		if info.Installing {
			l.setPhase(PhaseInstalling, "")
			time.Sleep(time.Second)
			continue
		}

		installed := dsh.Installed()
		needNode := !info.Node.Found || !info.Satisfies
		needNpm := !installed && !info.Npm.Found
		if needNode || needNpm {
			hint := noderuntime.VersionHint(info)
			l.setPhase(PhaseNeedInstall, hint)
			time.Sleep(time.Second)
			continue
		}

		l.mu.Lock()
		l.firstRunSticky = !installed
		l.mu.Unlock()
		l.setPhase(PhaseStarting, "")
		already, err := l.proc.Start(info)
		if err != nil {
			l.setPhase(PhaseError, err.Error())
			if !l.waitUntilRetry() {
				return
			}
			continue
		}
		if already {
			if dsh.Ready() {
				l.markReady()
				return
			}
		}

		var logf func(string)
		poll := 150 * time.Millisecond
		if !installed {
			logf = l.proc.AppendLog
			poll = 400 * time.Millisecond
		}
		if dsh.WaitReady(l.proc.Alive, l.stop, logf, l.proc.Logs, poll) {
			l.markReady()
			return
		}
		select {
		case <-l.stop:
			return
		default:
		}
		if !l.proc.Alive() {
			l.setPhase(PhaseError, "dsh 进程已退出，请查看下方日志后重试")
		} else {
			l.setPhase(PhaseError, "未能连上 http://127.0.0.1:3080")
		}
		if !l.waitUntilRetry() {
			return
		}
	}
}

func (l *Launcher) waitUntilRetry() bool {
	for {
		select {
		case <-l.stop:
			return false
		case <-time.After(300 * time.Millisecond):
		}
		l.mu.Lock()
		p := l.phase
		l.mu.Unlock()
		if p != PhaseError {
			return true
		}
	}
}

func (l *Launcher) markReady() {
	l.mu.Lock()
	l.firstRunSticky = false
	l.mu.Unlock()
	l.setPhase(PhaseReady, "")
	l.mu.Lock()
	cb := l.onReady
	l.mu.Unlock()
	if cb != nil {
		cb(dsh.DefaultURL)
	}
}

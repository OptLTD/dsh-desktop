package main

import (
	"io/fs"
	"log/slog"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	emb "github.com/OptLTD/dsh-desktop/embed"
	"github.com/OptLTD/dsh-desktop/internal/appdir"
	"github.com/OptLTD/dsh-desktop/internal/dsh"
	"github.com/OptLTD/dsh-desktop/internal/launcher"
	noderuntime "github.com/OptLTD/dsh-desktop/internal/runtime"
	"github.com/OptLTD/dsh-desktop/internal/version"
)

func main() {
	if err := appdir.Ensure(); err != nil {
		slog.Error("app data dir", "error", err)
		os.Exit(1)
	}
	noderuntime.EnsureUserEnv()
	noderuntime.RefreshPATH()

	inner := launcher.New()
	defer inner.Stop()

	var (
		app       *application.App
		win       application.Window
		allowQuit atomic.Bool
		prompting atomic.Bool
	)

	doQuit := func() {
		allowQuit.Store(true)
		inner.Stop()
		if win != nil {
			win.Close()
		}
		app.Quit()
	}

	askQuit := func() {
		if prompting.Swap(true) {
			return
		}
		go func() {
			msg := "关闭窗口将退出程序。确定要退出吗？"
			if inner.OwnsSidecar() {
				msg = "关闭窗口将退出程序，并停止本地 DeepSeek Harness 服务。\n确定要退出吗？"
			}
			// Windows MessageBox is MB_YESNO: UI shows 是/否, but the
			// callback is matched against the English labels "Yes"/"No".
			yesLabel, noLabel := "退出", "取消"
			if runtime.GOOS == "windows" {
				yesLabel, noLabel = "Yes", "No"
			}
			dlg := app.Dialog.Question().
				SetTitle("退出 DeepSeek Harness").
				SetMessage(msg)
			if win != nil {
				dlg.AttachToWindow(win)
			}
			// macOS Show() returns before the alert is dismissed; doQuit
			// must run in OnClick, not after Show().
			dlg.AddButton(yesLabel).OnClick(func() {
				prompting.Store(false)
				doQuit()
			})
			cancel := dlg.AddButton(noLabel).OnClick(func() {
				prompting.Store(false)
			})
			dlg.SetDefaultButton(cancel)
			dlg.SetCancelButton(cancel)
			dlg.Show()
			if runtime.GOOS == "windows" {
				prompting.Store(false)
			}
		}()
	}

	app = application.New(application.Options{
		Name: "DeepSeek Harness", Description: "Desktop wrapper for DeepSeek Harness",
		Assets: application.AssetOptions{
			Handler: splashHandler(inner),
		},
		ShouldQuit: func() bool {
			if allowQuit.Load() || !inner.ConfirmQuit() {
				return true
			}
			askQuit()
			return false
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	app.SetIcon(emb.AppIconPNG)
	slog.Info("dsh desktop", "version", version.Version, "data", appdir.Path())

	winOpts := application.WebviewWindowOptions{
		URL: "/", Title: "DeepSeek Harness",
		Width: 1200, Height: 800, MinWidth: 800, MinHeight: 600,
		BackgroundColour: application.NewRGB(245, 246, 248),
		// Injected on every navigation, including http://127.0.0.1:3080.
		JS: titlebarJS,
	}
	switch runtime.GOOS {
	case "darwin":
		winOpts.Mac = application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 38,
		}
	case "windows":
		winOpts.Frameless = false
	}
	win = app.Window.NewWithOptions(winOpts)
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if allowQuit.Load() || !inner.ConfirmQuit() {
			return
		}
		e.Cancel()
		askQuit()
	})
	inner.OnReady(func(url string) {
		navigate(win, url)
	})
	go inner.Run()

	if err := app.Run(); err != nil {
		slog.Error("app run", "error", err)
		os.Exit(1)
	}
}

func mustFrontend() fs.FS {
	dist, err := emb.GetFrontendDist()
	if err != nil {
		slog.Error("load frontend", "error", err)
		os.Exit(1)
	}
	return dist
}

func navigate(win application.Window, url string) {
	if url == "" {
		url = dsh.DefaultURL
	}
	slog.Info("navigate to dsh ui", "url", url)
	win.SetURL(url)
	// DSH is a SPA; re-bind after hydrate in case the first inject ran too early.
	go func() {
		for _, d := range []time.Duration{300 * time.Millisecond, time.Second, 3 * time.Second} {
			time.Sleep(d)
			win.ExecJS(titlebarJS)
		}
	}()
}

// titlebarJS installs a top-strip double-click zoom handler that talks to
// WKWebView directly. It must not depend on Wails --wails-draggable / IsMac(),
// which break after navigating to http://127.0.0.1:3080 (runtime URL becomes
// that origin + "/wails/runtime", which DSH does not serve).
const titlebarJS = `(function(){
  var H = 38;
  if (window.__dshDesktopTitlebar) return;
  window.__dshDesktopTitlebar = true;
  function zoom() {
    try {
      var h = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.external;
      if (h) h.postMessage('wails:drag:doubleclick');
    } catch (e) {}
  }
  document.addEventListener('dblclick', function(e) {
    if (e.clientY > H) return;
    e.preventDefault();
    e.stopPropagation();
    zoom();
  }, true);
})();
`

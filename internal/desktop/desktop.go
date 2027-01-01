//go:build desktop

package desktop

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"runtime"
	"time"

	"fyne.io/systray"
	webview "github.com/GopeedLab/webview_go"

	"guardian/internal/autostart"
)

//go:embed assets/tray.png
var trayPNG []byte

//go:embed assets/tray-template.png
var trayTemplatePNG []byte

//go:embed assets/tray.ico
var trayICO []byte

// Config holds the desktop shell settings.
type Config struct {
	Title       string
	URL         string
	Autostart   *autostart.Manager
	Smoke       bool
	StartHidden bool
	FocusCh     <-chan struct{}
	AutostartCh <-chan bool
}

// Run opens the native window and blocks until the user quits from the tray.
// Closing the window hides it to the tray; Open Guardian brings it back.
func Run(ctx context.Context, cfg Config) error {
	runtime.LockOSThread()

	if err := checkWebRuntime(); err != nil {
		return err
	}
	w := webview.New(false)
	if w == nil {
		return errors.New("could not open the native window")
	}
	defer w.Destroy()

	title := cfg.Title
	if title == "" {
		title = "Guardian"
	}
	w.SetTitle(title)
	w.SetSize(1120, 820, webview.HintNone)

	if cfg.Smoke {
		return runSmoke(w, cfg)
	}

	if !installCloseToTray(w.Window()) {
		log.Printf("guardian: close-to-tray is not available on %s; closing the window will exit", runtime.GOOS)
	} else if cfg.StartHidden {
		hideWindow(w.Window())
	}

	loadFailed := make(chan error, 1)
	w.SetEventHandler(func(event webview.Event) {
		switch event.Name {
		case "load-error":
			select {
			case loadFailed <- fmt.Errorf("could not load the local app (%s): %s", event.URL, event.Message):
			default:
			}
			log.Printf("guardian: %s %s %s", event.Name, event.URL, event.Message)
		case "closed":
			log.Printf("guardian: window closed")
		}
	})

	done := make(chan struct{})
	start, end := systray.RunWithExternalLoop(func() {
		setupTray(w, cfg.URL, cfg.Autostart, cfg.AutostartCh, done)
	}, func() {})

	// On macOS AppKit must already be running its event loop before the
	// status item is created; on Linux and Windows the tray can start first.
	if runtime.GOOS == "darwin" {
		go func() {
			t := time.NewTimer(350 * time.Millisecond)
			defer t.Stop()
			select {
			case <-t.C:
				w.Dispatch(start)
			case <-done:
			}
		}()
	} else {
		start()
	}

	errCh := make(chan error, 1)
	focusCh := cfg.FocusCh
	go func() {
		for {
			select {
			case <-ctx.Done():
				terminate(w)
				return
			case err := <-loadFailed:
				log.Printf("guardian: %v", err)
				errCh <- err
				terminate(w)
				return
			case _, ok := <-focusCh:
				if !ok {
					focusCh = nil
					continue
				}
				w.Dispatch(func() {
					w.Navigate(cfg.URL)
					focusWindow(w.Window())
				})
			case <-done:
				return
			}
		}
	}()

	w.Navigate(cfg.URL)
	w.Run()
	close(done)
	end()
	select {
	case runErr := <-errCh:
		return runErr
	default:
		return nil
	}
}

// terminate asks the UI thread to stop the event loop. On Windows
// PostQuitMessage only affects the calling thread, so termination must be
// dispatched to the UI thread rather than called from a background goroutine.
func terminate(w webview.WebView) {
	w.Dispatch(func() { w.Terminate() })
}

func setupTray(w webview.WebView, appURL string, auto *autostart.Manager, autostartSync <-chan bool, done <-chan struct{}) {
	if runtime.GOOS == "windows" {
		systray.SetIcon(trayICO)
	} else if runtime.GOOS == "darwin" {
		systray.SetTemplateIcon(trayTemplatePNG, trayPNG)
	} else {
		systray.SetIcon(trayPNG)
	}
	systray.SetTooltip("Guardian")
	systray.SetTitle("Guardian")

	openItem := systray.AddMenuItem("Open Guardian", "Bring the Guardian window to the front")
	systray.AddSeparator()

	var loginItem *systray.MenuItem
	var loginCh <-chan struct{}
	autoOn := false
	if auto != nil && auto.Available() {
		if on, err := auto.Enabled(); err == nil {
			autoOn = on
		}
		loginItem = systray.AddMenuItemCheckbox("Start Guardian when I sign in", "Open Guardian when you sign in", autoOn)
		loginCh = loginItem.ClickedCh
		systray.AddSeparator()
	}
	quitItem := systray.AddMenuItem("Quit Guardian", "Stop Guardian and close the window")

	go func() {
		for {
			select {
			case <-openItem.ClickedCh:
				w.Dispatch(func() {
					// Reload with the current session token fragment so reopening
					// after a restart or stripped URL always works.
					w.Navigate(appURL)
					focusWindow(w.Window())
				})
			case <-loginCh:
				next := !autoOn
				if err := auto.Set(next); err != nil {
					log.Printf("guardian: could not update start at login: %v", err)
					continue
				}
				autoOn = next
				if autoOn {
					loginItem.Check()
				} else {
					loginItem.Uncheck()
				}
			case enabled, ok := <-autostartSync:
				if !ok {
					autostartSync = nil
					continue
				}
				autoOn = enabled
				if loginItem != nil {
					if autoOn {
						loginItem.Check()
					} else {
						loginItem.Uncheck()
					}
				}
			case <-quitItem.ClickedCh:
				terminate(w)
				return
			case <-done:
				return
			}
		}
	}()
}

// runSmoke loads the real local UI in the webview, waits for the page load
// callback and exits; used by CI to prove the native window actually renders
// Guardian.
func runSmoke(w webview.WebView, cfg Config) error {
	loaded := make(chan struct{}, 1)
	failed := make(chan error, 1)
	if err := w.Bind("guardianSmokeReady", func() {
		log.Printf("guardian smoke: page reported ready")
		select {
		case loaded <- struct{}{}:
		default:
		}
	}); err != nil {
		return fmt.Errorf("bind smoke callback: %w", err)
	}
	w.SetEventHandler(func(event webview.Event) {
		log.Printf("guardian smoke: event %s %s %s", event.Name, event.URL, event.Message)
		if event.Name == "load-error" {
			select {
			case failed <- fmt.Errorf("load error %s: %s", event.URL, event.Message):
			default:
			}
		}
	})
	w.Init(`window.addEventListener("load", function () {
		if (window.guardianSmokeReady) { window.guardianSmokeReady(); }
	});`)

	result := make(chan error, 1)
	go func() {
		select {
		case <-loaded:
			time.Sleep(150 * time.Millisecond)
			result <- nil
			terminate(w)
		case err := <-failed:
			result <- err
			terminate(w)
		case <-time.After(20 * time.Second):
			result <- errors.New("timed out waiting for the UI to load in the webview")
			terminate(w)
		}
	}()

	log.Printf("guardian smoke: navigating to %s", cfg.URL)
	w.Navigate(cfg.URL)
	w.Run()
	log.Printf("guardian smoke: window loop ended")
	select {
	case err := <-result:
		return err
	default:
		return errors.New("the native window closed before the smoke check finished")
	}
}

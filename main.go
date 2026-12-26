package main

import (
	"log"
	"os"
	"runtime"
	"sync"

	"github.com/egoist/mygo"

	"veda/internal/app"
	"veda/internal/store"
	"veda/internal/ui"
)

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	wd, _ := os.Getwd()
	ctrl := app.New(func() string { return mygo.App.Version() })
	u := ui.New(ctrl)
	if err := u.RegisterProtocol(); err != nil {
		log.Printf("register preview protocol: %v", err)
	}
	external := app.NewExternalOpenCoordinator(ctrl)
	startupTargets := app.OpenTargetsFromArgs(os.Args, wd)

	settings, err := ctrl.Settings()
	if err != nil {
		settings = store.DefaultSettings()
	}
	ui.ApplyStartupTheme(settings)
	ui.ApplyStartupLocale(settings)
	ui.SetUpdaterPlugin(settings.General.AutoCheckUpdates)

	mygo.App.SetOpenFileExtensions(app.AssociatedFileExtensions...)

	var pendingMu sync.Mutex
	ready := false
	var pendingPaths []string
	handleOpenPath := func(path string) {
		pendingMu.Lock()
		if !ready {
			pendingPaths = append(pendingPaths, path)
			pendingMu.Unlock()
			return
		}
		pendingMu.Unlock()
		mygo.RunOnMain(func() { external.OpenPath(path, "", true) })
	}
	mygo.App.OnOpenFile(func(path string) { handleOpenPath(path) })
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		mygo.RunOnMain(func() {
			if len(app.OpenTargetsFromArgs(args, workingDir)) == 0 {
				u.FocusAnyWindow()
				return
			}
			external.OpenArgs(args, workingDir, false)
		})
	})

	mygo.App.WhenReady(func() {
		u.EnableUpdater()
		u.SetupMenu()
		var initial *mygo.Window
		if len(startupTargets) > 0 {
			first := startupTargets[0]
			initial = u.OpenTargetNewWindow(first, nil)
			external.SetInitialWindow(initial, false)
			if runtime.GOOS == "windows" {
				external.SuppressFrameworkOpen(first.Path)
			}
			for _, target := range startupTargets[1:] {
				external.OpenTarget(target)
				if runtime.GOOS == "windows" {
					external.SuppressFrameworkOpen(target.Path)
				}
			}
		} else {
			initial = u.OpenNewWindow(nil)
			external.SetInitialWindow(initial, true)
		}
		_ = initial
		pendingMu.Lock()
		ready = true
		queued := pendingPaths
		pendingPaths = nil
		pendingMu.Unlock()
		for _, path := range queued {
			external.OpenPath(path, "", true)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

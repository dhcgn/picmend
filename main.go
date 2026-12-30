// PicMend restores and colorizes old photos with several AI models and compares the results.
package main

import (
	"image"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"picmend/frontend"
	"picmend/internal/app"
	"picmend/internal/store"
)

// screenshotArg makes the running PicMend save a picture of its window, for example for an AI agent.
const screenshotArg = "--screenshot"

func main() {
	dir, err := store.DefaultDir()
	if err != nil {
		log.Fatal(err)
	}

	s, err := store.Open(dir)
	if err != nil {
		// There is no window yet, so leave a file the user can find.
		_ = os.WriteFile(dir+"-error.txt", []byte("PicMend could not start: "+err.Error()+"\n"), 0o600)
		log.Fatal(err)
	}
	core := app.New(s)
	core.Build = app.BuildInfo(version, buildDate)
	api := core.Handler()

	var window *application.WebviewWindow
	wails := application.New(application.Options{
		Name:        "PicMend",
		Description: "Restores and colorizes old photos",
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(frontend.Files()),
			// The interface talks to the core through the window itself. No network port is opened.
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(r.URL.Path, "/api/") {
						api.ServeHTTP(w, r)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
			DisableLogging: true,
		},
		// A second window would write to the same history and could pay twice.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "picmend.desktop",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if slices.Contains(data.Args, screenshotArg) {
					go func() { _, _ = core.Screenshot() }()
					return
				}
				if window != nil {
					window.Restore()
					window.Focus()
				}
				if len(data.Args) > 1 {
					go core.AddPaths(data.Args[1:])
				}
			},
		},
		OnShutdown: func() {
			core.Stop()
			core.Wait()
		},
	})

	if slices.Contains(os.Args, screenshotArg) {
		// A running PicMend would have taken over in application.New.
		log.Fatal("PicMend is not running, so there is no window to show.")
	}

	if err := addUpdates(wails, core); err != nil {
		log.Fatal(err) // only with a wrong build
	}
	core.Capture = func() (image.Image, error) { return capture(window) }
	core.Open = wails.Browser.OpenURL
	core.Pick = func(folder bool) ([]string, error) {
		d := wails.Dialog.OpenFile().AttachToWindow(window)
		if folder {
			d.CanChooseDirectories(true).CanChooseFiles(false).SetTitle("Add a folder with photos")
			path, err := d.PromptForSingleSelection()
			if path == "" {
				return nil, unlessCanceled(err)
			}
			return []string{path}, err
		}
		paths, err := d.SetTitle("Add photos").AddFilter("Photos (JPEG, PNG)", "*.jpg;*.jpeg;*.png").PromptForMultipleSelection()
		return paths, unlessCanceled(err)
	}

	window = wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: title(core.Build), Width: 1500, Height: 940, MinWidth: 1080, MinHeight: 680,
		BackgroundColour: application.NewRGB(233, 233, 233),
		EnableFileDrop:   true,
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		go core.AddPaths(files)
	})
	go func() {
		core.Restore()
		if len(os.Args) > 1 {
			core.AddPaths(os.Args[1:])
		}
	}()

	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
}

// unlessCanceled ignores that the user closed a dialog. Wails keeps this error internal.
func unlessCanceled(err error) error {
	if err != nil && strings.Contains(err.Error(), "cancelled by user") {
		return nil
	}
	return err
}

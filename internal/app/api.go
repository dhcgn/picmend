package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"sync"

	"picmend/internal/imaging"
)

// Handler serves /api/ for the interface. In the desktop app it is reached only through
// the window itself; no network port is opened.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) { reply(w, a.State(), nil) })
	mux.HandleFunc("GET /api/image/{id}", a.serveImage)
	post(mux, "/api/plan", func(o Order) (any, error) { return a.Plan(o), nil })
	post(mux, "/api/run", func(o Order) (any, error) { return nil, a.Start(o) })
	post(mux, "/api/stop", func(struct{}) (any, error) { a.Stop(); return nil, nil })
	post(mux, "/api/settings", func(c SettingsChange) (any, error) { return nil, a.ChangeSettings(c) })
	post(mux, "/api/check", func(in struct {
		Provider string `json:"provider"`
		Key      string `json:"key"`
	}) (any, error) {
		return nil, a.CheckKey(in.Provider, in.Key)
	})
	post(mux, "/api/screenshot", func(struct{}) (any, error) {
		path, err := a.Screenshot()
		return map[string]string{"path": path}, err
	})
	post(mux, "/api/add", func(in struct {
		Folder bool `json:"folder"`
	}) (any, error) {
		if a.Pick == nil {
			return AddResult{}, nil
		}
		paths, err := a.Pick(in.Folder)
		if err != nil || len(paths) == 0 {
			return AddResult{}, err
		}
		return a.AddPaths(paths), nil
	})
	post(mux, "/api/open", func(in struct {
		URL string `json:"url"`
	}) (any, error) {
		if a.Open == nil || !isProviderPage(in.URL) {
			return nil, errors.New("this page cannot be opened")
		}
		return nil, a.Open(in.URL)
	})
	post(mux, "/api/update", func(in struct {
		Install bool `json:"install"`
	}) (any, error) {
		if in.Install {
			return nil, a.InstallUpdate()
		}
		return nil, a.CheckUpdate(false)
	})
	post(mux, "/api/remove", func(in struct {
		IDs []string `json:"ids"`
	}) (any, error) {
		return nil, a.RemovePhotos(in.IDs)
	})
	post(mux, "/api/clear", func(struct{}) (any, error) { return nil, a.ClearPhotos() })
	type version struct {
		PhotoID   string `json:"photoId"`
		VersionID string `json:"versionId"`
	}
	post(mux, "/api/pick", func(v version) (any, error) { return nil, a.PickVersion(v.PhotoID, v.VersionID) })
	post(mux, "/api/details", func(v version) (any, error) { return nil, a.MakeDetails(v.PhotoID, v.VersionID) })
	post(mux, "/api/refresh", func(v version) (any, error) { a.refresh(v.PhotoID); return nil, nil })
	post(mux, "/api/show", func(v version) (any, error) {
		if path := a.file(v.VersionID); path != "" {
			return nil, showInFolder(path)
		}
		return nil, os.ErrNotExist
	})
	return mux
}

// isProviderPage allows only the web pages that the interface links to. Windows would open anything, also programs.
func isProviderPage(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.User == nil &&
		slices.Contains([]string{"replicate.com", "openai.com", "platform.openai.com"}, u.Host)
}

func post[T any](mux *http.ServeMux, path string, f func(T) (any, error)) {
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		var in T
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		out, err := f(in)
		reply(w, out, err)
	})
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		v = map[string]string{"error": err.Error()}
	} else if v == nil {
		v = struct{}{}
	}
	_ = json.NewEncoder(w).Encode(v)
}

type thumbCache struct {
	mu   sync.Mutex
	data map[string][]byte
	keys []string
}

// serveImage serves a picture that is on the list, in full or with ?side= as a preview.
func (a *App) serveImage(w http.ResponseWriter, r *http.Request) {
	path := a.file(r.PathValue("id"))
	if path == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "max-age=3600")
	side, _ := strconv.Atoi(r.URL.Query().Get("side"))
	if side <= 0 || side > 4000 {
		http.ServeFile(w, r, path)
		return
	}
	key := path + "|" + strconv.Itoa(side) + "|" + r.URL.Query().Get("t")
	a.thumbs.mu.Lock()
	data := a.thumbs.data[key]
	a.thumbs.mu.Unlock()
	if data == nil {
		img, err := imaging.Load(path)
		if err == nil {
			data, err = imaging.EncodeJPEG(imaging.Fit(img, side), 85)
		}
		if err != nil {
			http.Error(w, "cannot open this picture", http.StatusUnsupportedMediaType)
			return
		}
		a.thumbs.mu.Lock()
		if a.thumbs.data == nil {
			a.thumbs.data = map[string][]byte{}
		}
		if _, ok := a.thumbs.data[key]; !ok {
			a.thumbs.keys = append(a.thumbs.keys, key)
		}
		a.thumbs.data[key] = data
		if len(a.thumbs.keys) > 600 {
			delete(a.thumbs.data, a.thumbs.keys[0])
			a.thumbs.keys = a.thumbs.keys[1:]
		}
		a.thumbs.mu.Unlock()
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(data)
}

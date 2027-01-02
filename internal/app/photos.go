// Package app connects photos, models, costs and runs, and serves the interface.
package app

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"picmend/internal/catalog"
	"picmend/internal/imaging"
)

const detailsSuffix = "_original-details"

// Version is one picture made from a photo.
// pm:photos.version=A picture that a run or ref:pm:photos.original-details made from a photo, either restored or colorized.
// pm:+=It belongs to the ref:pm:photos.original by its file name. Not the same as ref:pm:operation.app-version.
type Version struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`  // file name
	Label      string  `json:"label"` // short name for people
	Kind       string  `json:"kind"`  // "restored" or "colorized"
	ModelID    string  `json:"modelId"`
	Details    bool    `json:"details"`    // original with AI colors only
	CanDetails bool    `json:"canDetails"` // true if a details version can still be made
	Seconds    float64 `json:"seconds"`
	CostUSD    float64 `json:"costUsd"`
	Prompt     string  `json:"prompt"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Stamp      int64   `json:"stamp"`
	path       string
}

// Photo is an original with all its versions.
// pm:photos.original=The photo file that the user added, usually a scan. PicMend never changes it. The interface calls it original scan.
// pm:+=In the code, `Photo` is the original together with its versions.
type Photo struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Folder        string    `json:"folder"`
	Width         int       `json:"width"`
	Height        int       `json:"height"`
	BlackAndWhite bool      `json:"blackAndWhite"`
	Stamp         int64     `json:"stamp"`
	PickedID      string    `json:"pickedId"`
	Restored      bool      `json:"restored"` // from the saved list, not added just now
	Versions      []Version `json:"versions"`
	path          string
}

func idFor(path string) string {
	sum := sha1.Sum([]byte(path))
	return hex.EncodeToString(sum[:8])
}

func isPicture(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png":
		return true
	}
	return false
}

func baseName(path string) string {
	name := filepath.Base(path)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// isResult reports whether a file name looks like a result of PicMend or of the earlier scripts.
func isResult(base string) bool {
	if strings.Contains(base, "_colorized_") {
		return true
	}
	return slices.ContainsFunc(catalog.Models(), func(m catalog.Model) bool { return strings.Contains(base, "_"+m.Slug()) })
}

// AddResult says what happened to added files.
type AddResult struct {
	Added       int      `json:"added"`
	Results     int      `json:"results"` // skipped, because they belong to an original
	Unsupported int      `json:"unsupported"`
	Problems    []string `json:"problems"`
}

func (r AddResult) text() string {
	var parts []string
	switch r.Added {
	case 0:
		parts = append(parts, "No new photos added")
	case 1:
		parts = append(parts, "1 photo added")
	default:
		parts = append(parts, fmt.Sprintf("%d photos added", r.Added))
	}
	if r.Results > 0 {
		parts = append(parts, fmt.Sprintf("%d earlier results are shown with their originals", r.Results))
	}
	if r.Unsupported > 0 {
		parts = append(parts, fmt.Sprintf("%d files are not JPEG or PNG", r.Unsupported))
	}
	parts = append(parts, r.Problems...)
	return strings.Join(parts, ". ") + "."
}

// AddPaths adds photos and all photos directly inside folders.
func (a *App) AddPaths(paths []string) AddResult {
	var res AddResult
	var files []string
	for _, p := range paths {
		p = filepath.Clean(p)
		st, err := os.Stat(p)
		if err != nil {
			res.Problems = append(res.Problems, "Cannot open "+filepath.Base(p))
			continue
		}
		if !st.IsDir() {
			files = append(files, p)
			continue
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			res.Problems = append(res.Problems, "Cannot open the folder "+filepath.Base(p))
			continue
		}
		for _, e := range entries {
			// Other files in a folder are normal, so they are not reported.
			if !e.IsDir() && isPicture(e.Name()) {
				files = append(files, filepath.Join(p, e.Name()))
			}
		}
	}
	var originals []string
	for _, f := range files {
		switch {
		case !isPicture(f):
			res.Unsupported++
		case isResult(baseName(f)):
			res.Results++
		default:
			originals = append(originals, f)
		}
	}
	a.load(originals, func(path string, p *Photo, err error) {
		if err != nil {
			res.Problems = append(res.Problems, err.Error())
		} else if p != nil && a.addPhoto(p) {
			res.Added++
			if err := a.store.List(path); err != nil {
				res.Problems = append(res.Problems, "The photo list could not be saved: "+err.Error())
			}
		}
	})
	a.setNotice(res.text())
	return res
}

// Restore opens the photos of the saved list. A deleted photo is taken off the list. If its
// whole folder is missing, for example on a drive that is not connected, it only stays hidden.
func (a *App) Restore() {
	a.setLoading(true)
	defer a.setLoading(false)
	away := 0
	a.load(a.store.Photos(), func(path string, p *Photo, err error) {
		if p != nil {
			p.Restored = true
			a.addPhoto(p)
		} else if err != nil {
			if _, folder := os.Stat(filepath.Dir(path)); folder == nil && errors.Is(err, fs.ErrNotExist) {
				_ = a.store.Unlist(path)
			} else {
				away++
			}
		}
	})
	if away > 0 {
		a.setNotice(fmt.Sprintf("Photos that cannot be opened right now: %d. They come back when their folder is available again.", away))
	}
}

func (a *App) setLoading(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loading = on
}

// load opens photos and hands them over in order. Opening takes time, so several are read at once.
func (a *App) load(paths []string, each func(path string, p *Photo, err error)) {
	type loaded struct {
		photo *Photo
		err   error
	}
	slots := make([]chan loaded, len(paths))
	busy := make(chan struct{}, max(2, runtime.GOMAXPROCS(0)/2))
	for i := range slots {
		slots[i] = make(chan loaded, 1)
	}
	go func() {
		for i, f := range paths {
			busy <- struct{}{}
			go func() {
				p, err := a.openPhoto(f)
				slots[i] <- loaded{p, err}
				<-busy
			}()
		}
	}()
	for i := range slots {
		l := <-slots[i]
		each(paths[i], l.photo, l.err)
	}
}

// openPhoto reads a photo. It returns nil if the photo is already on the list.
func (a *App) openPhoto(path string) (*Photo, error) {
	id := idFor(path)
	a.mu.Lock()
	known := a.photo(id) != nil
	a.mu.Unlock()
	if known {
		return nil, nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	img, err := imaging.Load(path)
	if err != nil {
		return nil, fmt.Errorf("%s is damaged or not a real JPEG or PNG", filepath.Base(path))
	}
	p := &Photo{
		ID: id, Name: filepath.Base(path), Folder: filepath.Dir(path), path: path,
		Width: img.Rect.Dx(), Height: img.Rect.Dy(), Stamp: st.ModTime().UnixMilli(),
		BlackAndWhite: imaging.Colorfulness(img) < imaging.BlackAndWhiteLimit,
	}
	p.Versions = a.findVersions(path)
	p.PickedID = a.pickedID(p)
	return p, nil
}

func (a *App) addPhoto(p *Photo) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	// The list can be cleared while its photos are still being opened.
	if a.photo(p.ID) != nil || p.Restored && !a.store.Listed(p.path) {
		return false
	}
	a.photos = append(a.photos, p)
	return true
}

func (a *App) pickedID(p *Photo) string {
	picked := a.store.Pick(p.path)
	for _, v := range p.Versions {
		if picked != "" && v.path == picked {
			return v.ID
		}
	}
	return ""
}

// photo needs the lock.
func (a *App) photo(id string) *Photo {
	for _, p := range a.photos {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// refresh looks for new or deleted versions of a photo.
func (a *App) refresh(id string) {
	a.mu.Lock()
	p := a.photo(id)
	a.mu.Unlock()
	if p == nil {
		return
	}
	versions := a.findVersions(p.path)
	a.mu.Lock()
	defer a.mu.Unlock()
	p.Versions = versions
	p.PickedID = a.pickedID(p)
}

// findVersions lists the results that belong to a photo, by file name.
func (a *App) findVersions(path string) []Version {
	base := baseName(path)
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil
	}
	out := []Version{}
	names := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !isPicture(name) || !strings.HasPrefix(name, base+"_") {
			continue
		}
		v, ok := parseVersion(strings.TrimPrefix(baseName(name), base+"_"))
		if !ok {
			continue
		}
		st, err := e.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(filepath.Dir(path), name)
		info, err := imaging.ReadInfo(full)
		if err != nil {
			continue
		}
		v.ID, v.Name, v.path, v.Stamp = idFor(full), name, full, st.ModTime().UnixMilli()
		v.Width, v.Height = info.Width, info.Height
		if h, ok := a.store.EntryFor(full); ok {
			v.Seconds, v.CostUSD, v.Prompt = h.Seconds, h.CostUSD, h.Prompt
		}
		names[baseName(name)] = true
		out = append(out, v)
	}
	for i := range out {
		m, ok := modelByID(out[i].ModelID)
		out[i].CanDetails = !out[i].Details && ok && (out[i].Kind == "colorized" || !m.NoColorFix) &&
			!names[baseName(out[i].Name)+detailsSuffix]
	}
	slices.SortStableFunc(out, func(x, y Version) int {
		if x.Kind != y.Kind {
			return strings.Compare(y.Kind, x.Kind) // restored first
		}
		return strings.Compare(x.Name, y.Name)
	})
	return out
}

// parseVersion reads "google_nano-banana-pro_v2_original-details" and similar names.
func parseVersion(rest string) (Version, bool) {
	v := Version{Kind: "restored"}
	var from string
	if before, after, ok := strings.Cut(rest, "colorized_"); ok && (before == "" || strings.HasSuffix(before, "_")) {
		v.Kind = "colorized"
		rest, from = after, strings.TrimSuffix(before, "_")
	}
	m, tail, ok := cutModel(rest)
	if !ok {
		return v, false
	}
	v.ModelID = m.ID
	if t, found := strings.CutSuffix(tail, detailsSuffix); found {
		v.Details, tail = true, t
	}
	parts := []string{m.Label}
	if tag := strings.ReplaceAll(strings.Trim(tail, "_"), "_", " "); tag != "" {
		parts = append(parts, tag)
	}
	v.Label = strings.Join(parts, " ")
	if from != "" {
		if fm, ftail, ok := cutModel(from); ok {
			v.Label += " from " + strings.TrimSpace(fm.Label+" "+strings.Trim(ftail, "_"))
		}
	}
	return v, true
}

func cutModel(s string) (catalog.Model, string, bool) {
	for _, m := range catalog.Models() {
		if tail, ok := strings.CutPrefix(s, m.Slug()); ok && (tail == "" || tail[0] == '_') {
			return m, tail, true
		}
	}
	return catalog.Model{}, "", false
}

func modelByID(id string) (catalog.Model, bool) {
	for _, m := range catalog.Models() {
		if m.ID == id {
			return m, true
		}
	}
	return catalog.Model{}, false
}

// resultBase returns the name of a new result without extension. The number is the next
// one that is not in use, so existing files always stay.
func resultBase(source string, m catalog.Model, mode catalog.Mode, reserved map[string]bool) string {
	prefix := filepath.Join(filepath.Dir(source), baseName(source)) + "_"
	letter := "v"
	if mode == catalog.Colorize {
		prefix += "colorized_"
		letter = "c"
	}
	prefix += m.Slug() + "_" + letter
	used := map[string]bool{}
	if entries, err := os.ReadDir(filepath.Dir(source)); err == nil {
		for _, e := range entries {
			used[strings.ToLower(filepath.Join(filepath.Dir(source), baseName(e.Name())))] = true
		}
	}
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s%d", prefix, n)
		if !used[strings.ToLower(name)] && !reserved[name] {
			reserved[name] = true
			return name
		}
	}
}

// makeDetails writes the original-details version next to a result.
// pm:photos.original-details=A free ref:pm:photos.version, calculated on this computer: the ref:pm:runs.source with only the colors of an ref:pm:photos.ai-result,
// pm:+=so nothing is added or removed, but dust and scratches stay. Not possible if the AI changed the proportions by more than 3 %,
// pm:+=or for restored photos if the model does not correct colors. Not the same as ref:pm:photos.original. The code also calls it details.
func makeDetails(source, result string, mode catalog.Mode) (string, error) {
	original, err := imaging.Load(source)
	if err != nil {
		return "", err
	}
	ai, err := imaging.Load(result)
	if err != nil {
		return "", err
	}
	method := imaging.RestoredColors
	if mode == catalog.Colorize {
		method = imaging.ColorizedDetails
	}
	img, err := method(original, ai)
	if err != nil {
		return "", err
	}
	data, err := imaging.EncodeJPEG(img, 95)
	if err != nil {
		return "", err
	}
	target := strings.TrimSuffix(result, filepath.Ext(result)) + detailsSuffix + ".jpg"
	return target, imaging.WriteNew(target, imaging.WithExif(data, exifOf(source)))
}

func exifOf(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return imaging.ExifSegment(data)
}

// saveResult stores an AI picture as JPEG with the date and title of the original.
// pm:photos.ai-result=A ref:pm:photos.version as the model drew it. The model draws the whole picture again, so it can add, remove or change things.
// pm:+=The opposite is ref:pm:photos.original-details.
func saveResult(data []byte, base, source string) (string, error) {
	if len(data) < 3 {
		return "", fs.ErrInvalid
	}
	if data[0] != 0xFF || data[1] != 0xD8 {
		img, err := imaging.Decode(data)
		if err != nil {
			// Unknown format: keep the picture that was paid for exactly as it is.
			ext := ".bin"
			if len(data) > 12 && string(data[8:12]) == "WEBP" {
				ext = ".webp"
			}
			return base + ext, imaging.WriteNew(base+ext, data)
		}
		if data, err = imaging.EncodeJPEG(img, 95); err != nil {
			return "", err
		}
	}
	return base + ".jpg", imaging.WriteNew(base+".jpg", imaging.WithExif(data, exifOf(source)))
}

func (a *App) setNotice(text string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.notice = Notice{ID: time.Now().UnixNano(), Text: text}
}

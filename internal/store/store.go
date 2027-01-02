// Package store keeps settings, keys and the history of all runs in the app data folder.
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"picmend/internal/catalog"
)

// Config is the content of config.json. The keys are stored as readable text.
// pm:operation.api-key=The secret that lets PicMend use an account at OpenAI or Replicate, which calls it token. Stored as readable text.
// pm:+=Not the same as ref:pm:runs.job-key or ref:pm:operation.update-key.
type Config struct {
	ReplicateKey  string             `json:"replicate_api_token"`
	OpenAIKey     string             `json:"openai_api_key"`
	RunLimitUSD   float64            `json:"budget_per_run_usd"`
	MonthLimitUSD float64            `json:"budget_per_month_usd"`
	Parallel      int                `json:"parallel_jobs"`
	MaxUploadSide int                `json:"max_upload_side"`
	Prices        map[string]float64 `json:"prices_usd"`
	Scenes        []catalog.Scene    `json:"custom_scenes"`
	Prompts       map[string]string  `json:"changed_prompts,omitempty"` // only prompts that differ from the original
	NoUpdateCheck bool               `json:"no_update_check,omitempty"` // do not look for a new version at start
}

func defaults() Config {
	return Config{RunLimitUSD: 2, MonthLimitUSD: 20, Parallel: 3, MaxUploadSide: 3072, Prices: map[string]float64{}}
}

// Entry is one finished or failed job.
type Entry struct {
	Time    time.Time `json:"time"`
	Photo   string    `json:"photo"`
	Model   string    `json:"model"`
	Mode    string    `json:"mode"`
	Scene   string    `json:"scene,omitempty"`
	Prompt  string    `json:"prompt,omitempty"`
	Key     string    `json:"key"` // same photo, model and prompt = same key
	Status  string    `json:"status"`
	Error   string    `json:"error,omitempty"`
	Seconds float64   `json:"seconds"`
	CostUSD float64   `json:"cost_usd"`
	// pm:costs.exact=A cost calculated from the tokens that the provider reported, with the token prices built into PicMend. Only OpenAI reports them.
	//
	// pm:costs.estimated=A cost from the price table, because the provider reports none, as with Replicate. The settings can change these prices.
	// pm:+=Without a picture it counts as $0, even if the provider charged something. Not the same as ref:pm:costs.forecast.
	Exact    bool   `json:"cost_exact"`
	RemoteID string `json:"remote_id,omitempty"`
	File     string `json:"file,omitempty"`
}

// Store reads and writes the app data folder.
type Store struct {
	Dir string

	mu      sync.Mutex
	config  Config
	history []Entry
	picks   map[string]string // photo path -> picked version path
	photos  []string          // paths of the photo list
}

// DefaultDir is %APPDATA%\PicMend on Windows.
// pm:operation.app-data=The folder `%APPDATA%\PicMend` with settings, keys, photo list, history, best versions, screenshots and ref:pm:operation.rescued pictures.
// pm:+=All other results are next to their originals.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "PicMend"), nil
}

// Open loads everything. A damaged file is reported and never overwritten silently.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{Dir: dir, config: defaults(), picks: map[string]string{}}
	if err := readJSON(s.path("config.json"), &s.config); err != nil {
		return nil, err
	}
	if s.config.Prices == nil {
		s.config.Prices = map[string]float64{}
	}
	if err := readJSON(s.path("picks.json"), &s.picks); err != nil {
		return nil, err
	}
	if err := s.readHistory(); err != nil {
		return nil, err
	}
	if err := readJSON(s.path("photos.json"), &s.photos); err != nil {
		return nil, err
	}
	if s.photos == nil {
		// There was no saved list yet: start with the photos that were processed before.
		s.photos = []string{}
		for _, e := range s.history {
			if _, err := os.Stat(e.Photo); err == nil && e.Status == "done" && !slices.Contains(s.photos, e.Photo) {
				s.photos = append(s.photos, e.Photo)
			}
		}
	}
	return s, nil
}

func (s *Store) readHistory() error {
	f, err := os.Open(s.path("history.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		var e Entry
		if json.Unmarshal(lines.Bytes(), &e) == nil { // skip a line cut off by a crash
			s.history = append(s.history, e)
		}
	}
	return lines.Err()
}

// Photos returns the paths on the saved photo list.
func (s *Store) Photos() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.photos)
}

// Listed reports whether a photo is on the saved list.
func (s *Store) Listed(photo string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.photos, photo)
}

// List puts a photo on the saved list.
func (s *Store) List(photo string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Contains(s.photos, photo) {
		return nil
	}
	s.photos = append(s.photos, photo)
	return writeJSON(s.path("photos.json"), s.photos)
}

// Unlist takes photos off the saved list, or all of them if none is named. The history
// stays: it holds the costs of the month and the results that were already paid for.
func (s *Store) Unlist(photos ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := []string{}
	for _, p := range s.photos {
		if len(photos) > 0 && !slices.Contains(photos, p) {
			kept = append(kept, p)
		}
	}
	s.photos = kept
	return writeJSON(s.path("photos.json"), s.photos)
}

func (s *Store) path(name string) string { return filepath.Join(s.Dir, name) }

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s is damaged: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Config returns a copy of the settings.
func (s *Store) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.copyConfig()
}

func (s *Store) copyConfig() Config {
	c := s.config
	c.Prices = make(map[string]float64, len(s.config.Prices))
	for k, v := range s.config.Prices {
		c.Prices[k] = v
	}
	c.Scenes = slices.Clone(s.config.Scenes)
	c.Prompts = maps.Clone(s.config.Prompts)
	return c
}

// Update changes the settings and saves them.
func (s *Store) Update(change func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.copyConfig()
	if err := change(&c); err != nil {
		return err
	}
	if err := writeJSON(s.path("config.json"), c); err != nil {
		return err
	}
	s.config = c
	return nil
}

// Add appends a job to the history.
func (s *Store) Add(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append(s.history, e)
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.path("history.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

// SpentThisMonth adds up the known costs of the current month.
func (s *Store) SpentThisMonth(now time.Time) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum float64
	for _, e := range s.history {
		t := e.Time.In(now.Location())
		if t.Year() == now.Year() && t.Month() == now.Month() {
			sum += e.CostUSD
		}
	}
	return sum
}

// Seconds returns the typical time of a model: the middle of its last 9 successful runs.
// The start value counts as one run, so a single outlier does not dominate.
func (s *Store) Seconds(model string, start float64) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	values := []float64{start}
	for _, e := range slices.Backward(s.history) {
		if e.Model == model && e.Status == "done" && e.Seconds > 0 {
			if values = append(values, e.Seconds); len(values) >= 10 {
				break
			}
		}
	}
	slices.Sort(values)
	mid := len(values) / 2
	if len(values)%2 == 0 {
		return (values[mid-1] + values[mid]) / 2
	}
	return values[mid]
}

// Finished returns the file made earlier with the same key, if it still exists.
func (s *Store) Finished(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range slices.Backward(s.history) {
		if e.Key == key && e.Status == "done" && e.File != "" {
			if _, err := os.Stat(e.File); err == nil {
				return e.File, true
			}
		}
	}
	return "", false
}

// EntryFor returns the history entry that made a file.
func (s *Store) EntryFor(file string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range slices.Backward(s.history) {
		if e.File == file {
			return e, true
		}
	}
	return Entry{}, false
}

// Pick returns the picked version of a photo.
func (s *Store) Pick(photo string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.picks[photo]
}

// SetPick remembers the picked version. An empty version removes the pick.
func (s *Store) SetPick(photo, version string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if version == "" {
		delete(s.picks, photo)
	} else {
		s.picks[photo] = version
	}
	return writeJSON(s.path("picks.json"), s.picks)
}

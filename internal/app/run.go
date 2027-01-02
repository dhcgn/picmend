package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"picmend/internal/catalog"
	"picmend/internal/imaging"
	"picmend/internal/provider"
	"picmend/internal/store"
)

// Order is what the user wants to run.
// pm:runs.order=What the user wants: photos × models, with ref:pm:prompts.mode, ref:pm:prompts.scene, ref:pm:prompts.note and options.
// pm:+=It becomes the jobs of a ref:pm:runs.run.
type Order struct {
	PhotoIDs  []string     `json:"photoIds"`
	ModelIDs  []string     `json:"modelIds"`
	Mode      catalog.Mode `json:"mode"`
	SceneID   string       `json:"sceneId"`
	Note      string       `json:"note"`
	Details   bool         `json:"details"`
	UsePicked bool         `json:"usePicked"` // colorize the picked restored version
	Again     bool         `json:"again"`     // also pay for results that already exist
}

// Plan is the forecast for an order. Making a plan costs nothing.
// pm:costs.forecast=Number of pictures, cost and time of an ref:pm:runs.order before it starts, with warnings and the reason if it cannot start.
// pm:+=The code calls it plan. Not the same as ref:pm:costs.estimated, which is known afterwards.
type Plan struct {
	Jobs     int      `json:"jobs"`
	Skipped  int      `json:"skipped"`
	CostUSD  float64  `json:"costUsd"`
	Unknown  []string `json:"unknown"` // models without a known price
	Seconds  float64  `json:"seconds"`
	Warnings []string `json:"warnings"`
	Blocked  string   `json:"blocked"`
	Prompt   string   `json:"prompt"`
}

// Job is one photo with one model.
// pm:runs.job=One photo with one model, the smallest part of a ref:pm:runs.run. It makes one ref:pm:photos.ai-result and,
// pm:+=if the user wants it and it is possible, its ref:pm:photos.original-details.
//
// pm:runs.job-state=Where a ref:pm:runs.job is: `queued`, `running`, then `done`, `failed` or `stopped`. A job that never starts
// pm:+=goes from `queued` to `stopped`, or to `skipped` if an earlier job found that the provider rejects the ref:pm:operation.api-key
// pm:+=or has no credit left, or if a ref:pm:costs.limit would be passed.
// pm:+=Results left out by ref:pm:runs.never-pay-twice are not skipped jobs, although `Plan.Skipped` counts them.
type Job struct {
	ID       int     `json:"id"`
	PhotoID  string  `json:"photoId"`
	Photo    string  `json:"photo"`
	ModelID  string  `json:"modelId"`
	Model    string  `json:"model"`
	Status   string  `json:"status"` // queued, running, done, failed, skipped, stopped
	Progress float64 `json:"progress"`
	Seconds  float64 `json:"seconds"`
	CostUSD  float64 `json:"costUsd"`
	Error    string  `json:"error"`
	Notes    string  `json:"notes"`

	expected float64
	price    float64
	started  time.Time
	model    catalog.Model
	// pm:runs.source=The picture that a ref:pm:runs.job works on: the ref:pm:photos.original or, for colorizing if the user wants it,
	// pm:+=the ref:pm:photos.best-version if that is a restored one.
	source   string
	base     string
	key      string
	order    *Order
	prompt   string
	original string
}

// RunState is the progress of a run.
type RunState struct {
	Active   bool    `json:"active"`
	Jobs     []Job   `json:"jobs"`
	Progress float64 `json:"progress"`
	Left     float64 `json:"secondsLeft"`
	CostUSD  float64 `json:"costUsd"`
}

// run is one started order.
// pm:runs.run=One started ref:pm:runs.order. It works on several jobs at once, three if the user has not changed it.
// pm:+=Only one run can be active. `Provider.Run` and a few comments mean a single ref:pm:runs.job instead.
type run struct {
	jobs     []*Job
	parallel int
	cancel   context.CancelFunc
	active   bool
	done     chan struct{}
}

func (a *App) prepare(o Order) (Plan, []*Job) {
	var plan Plan
	c := a.store.Config()
	if o.Mode != catalog.Colorize {
		o.Mode = catalog.Restore
	}
	var scene catalog.Scene
	for _, s := range scenes(c) {
		if s.ID == o.SceneID || scene.ID == "" {
			scene = s
		}
	}
	for _, r := range withChanges(catalog.Rules(), c) {
		if r.ID == string(o.Mode) {
			plan.Prompt = catalog.Prompt(r, scene, o.Note)
		}
	}

	a.mu.Lock()
	var photos []Photo
	for _, p := range a.photos {
		if slices.Contains(o.PhotoIDs, p.ID) {
			photos = append(photos, *p)
		}
	}
	a.mu.Unlock()

	var models []ModelState
	for _, m := range a.models(c) {
		if slices.Contains(o.ModelIDs, m.ID) && m.Can(o.Mode) {
			models = append(models, m)
		}
	}

	warn := func(format string, args ...any) {
		if w := fmt.Sprintf(format, args...); !slices.Contains(plan.Warnings, w) {
			plan.Warnings = append(plan.Warnings, w)
		}
	}
	var small, shape, colored, gray []string
	reserved := map[string]bool{}
	var jobs []*Job
	for _, p := range photos {
		source := p.path
		if o.Mode == catalog.Colorize {
			if o.UsePicked {
				for _, v := range p.Versions {
					if v.ID == p.PickedID && v.Kind == "restored" {
						source = v.path
					}
				}
			}
			if !p.BlackAndWhite {
				colored = append(colored, p.Name)
			}
		} else if p.BlackAndWhite && scene.ID != "bw" && scene.ID != "general" && !scene.Custom {
			gray = append(gray, p.Name)
		}
		if max(p.Width, p.Height) < 1800 {
			small = append(small, p.Name)
		}
		for _, m := range models {
			if m.ChangesShape(p.Width, p.Height) && !slices.Contains(shape, p.Name) {
				shape = append(shape, p.Name)
			}
			j := &Job{
				PhotoID: p.ID, Photo: p.Name, ModelID: m.ID, Model: m.Label, Status: "queued",
				expected: m.Seconds, price: m.PriceUSD, model: m.Model, source: source, original: p.path,
				prompt: plan.Prompt, order: &o,
			}
			if !m.Prompt {
				j.prompt = ""
			}
			j.key = jobKey(j, o.Mode)
			// pm:runs.never-pay-twice=A ref:pm:runs.order makes no ref:pm:runs.job for a result that the history already has with the same
			// pm:+=ref:pm:runs.job-key, as long as the file exists and the user does not ask for it again. During a run, a request that may already have cost
			// pm:+=money is not repeated either.
			if _, ok := a.store.Finished(j.key); ok && !o.Again {
				plan.Skipped++
				continue
			}
			j.base = resultBase(source, m.Model, o.Mode, reserved)
			j.ID = len(jobs) + 1
			jobs = append(jobs, j)
			plan.CostUSD += m.PriceUSD
			if m.PriceUSD == 0 && !slices.Contains(plan.Unknown, m.Label) {
				plan.Unknown = append(plan.Unknown, m.Label)
			}
		}
	}
	plan.Jobs = len(jobs)
	plan.Seconds = remaining(jobs, c.Parallel, time.Now())

	if len(small) > 0 {
		warn("Small scan: %s. The models have to invent fine details, so check the faces. A new scan with more dpi helps most.", names(small))
	}
	if len(shape) > 0 {
		warn("Nano Banana will change the shape of %s. There will be no original-details version from it.", names(shape))
	}
	if len(gray) > 0 {
		warn("Black and white: %s. The kind of photo \"Black and white\" fits better.", names(gray))
	}
	if len(colored) > 0 {
		warn("Already in color: %s.", names(colored))
	}
	if len(plan.Unknown) > 0 {
		warn("No price is known for %s, so the budget cannot include it. You can enter a price in the settings.", strings.Join(plan.Unknown, ", "))
	}

	spent := a.store.SpentThisMonth(time.Now())
	missing := func(name string) bool {
		return slices.ContainsFunc(jobs, func(j *Job) bool { return j.model.Provider == name })
	}
	switch {
	case len(photos) == 0:
		plan.Blocked = "Select at least one photo."
	case len(models) == 0:
		plan.Blocked = "Select at least one model."
	case len(jobs) == 0:
		plan.Blocked = "These results already exist."
	case missing("replicate") && c.ReplicateKey == "":
		plan.Blocked = "The Replicate token is missing. Add it in the settings."
	case missing("openai") && c.OpenAIKey == "":
		plan.Blocked = "The OpenAI key is missing. Add it in the settings."
	case plan.CostUSD > c.RunLimitUSD+1e-9:
		plan.Blocked = fmt.Sprintf("This run would cost about $%.2f. Your limit per run is $%.2f.", plan.CostUSD, c.RunLimitUSD)
	case spent+plan.CostUSD > c.MonthLimitUSD+1e-9:
		plan.Blocked = fmt.Sprintf("You have used $%.2f this month. With this run you would pass your limit of $%.2f.", spent, c.MonthLimitUSD)
	}
	return plan, jobs
}

func names(list []string) string {
	if len(list) > 2 {
		return fmt.Sprintf("%s and %d more", list[0], len(list)-1)
	}
	return strings.Join(list, " and ")
}

// jobKey is the same only for the same photo, model, settings and prompt.
// pm:runs.job-key=Hash of path, size and change date of the ref:pm:runs.source, the model and its settings, the ref:pm:prompts.mode and the ref:pm:prompts.prompt.
// pm:+=It makes ref:pm:runs.never-pay-twice possible. The history calls it `key`. Not the same as ref:pm:operation.api-key.
func jobKey(j *Job, mode catalog.Mode) string {
	size, stamp := int64(0), int64(0)
	if st, err := os.Stat(j.source); err == nil {
		size, stamp = st.Size(), st.ModTime().UnixMilli()
	}
	settings, _ := json.Marshal(j.model.Input)
	sum := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%d|%s|%s|%s|%s", j.source, size, stamp, j.model.ID, mode, settings, j.prompt))
	return hex.EncodeToString(sum[:12])
}

// Plan makes a forecast.
func (a *App) Plan(o Order) Plan {
	plan, _ := a.prepare(o)
	return plan
}

// Start begins a run in the background.
func (a *App) Start(o Order) error {
	plan, jobs := a.prepare(o)
	if plan.Blocked != "" {
		return errors.New(plan.Blocked)
	}
	c := a.store.Config()
	providers := map[string]provider.Provider{}
	for _, j := range jobs {
		if providers[j.model.Provider] == nil {
			p, err := a.NewProvider(j.model.Provider, c)
			if err != nil {
				return err
			}
			providers[j.model.Provider] = p
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{jobs: jobs, parallel: max(1, c.Parallel), cancel: cancel, active: true, done: make(chan struct{})}
	a.mu.Lock()
	if a.run != nil && a.run.active {
		a.mu.Unlock()
		cancel()
		return errors.New("A run is still active.")
	}
	if a.update.State == "restarting" {
		a.mu.Unlock()
		cancel()
		return errors.New("PicMend is restarting for an update.")
	}
	a.run = r
	a.mu.Unlock()
	go a.work(ctx, r, providers, c)
	return nil
}

// Stop ends the active run. Jobs that are already running are canceled at the provider.
func (a *App) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.run != nil && a.run.active {
		a.run.cancel()
	}
}

// Wait blocks until the active run has ended.
func (a *App) Wait() {
	a.mu.Lock()
	r := a.run
	a.mu.Unlock()
	if r != nil {
		<-r.done
	}
}

type upload struct {
	once          sync.Once
	data          []byte
	width, height int
	err           error
	left          int
}

func (a *App) work(ctx context.Context, r *run, providers map[string]provider.Provider, c store.Config) {
	defer close(r.done)
	defer r.cancel()

	// Each photo is prepared once and forgotten after its last job.
	uploads := map[string]*upload{}
	for _, j := range r.jobs {
		if uploads[j.source] == nil {
			uploads[j.source] = &upload{}
		}
		uploads[j.source].left++
	}
	broken := map[string]string{} // provider -> error that affects all its jobs
	spentBefore := a.store.SpentThisMonth(time.Now())

	next := make(chan *Job)
	var wg sync.WaitGroup
	for range min(r.parallel, len(r.jobs)) {
		wg.Go(func() {
			for j := range next {
				if a.claim(ctx, r, j, broken, spentBefore, c) {
					a.do(ctx, j, providers[j.model.Provider], uploads[j.source], c, r)
				}
				a.mu.Lock()
				if up := uploads[j.source]; up.left <= 1 {
					up.data = nil
				} else {
					up.left--
				}
				if j.Status == "failed" && isAccountError(j.Error) {
					broken[j.model.Provider] = j.Error
				}
				a.mu.Unlock()
				a.refresh(j.PhotoID)
			}
		})
	}
	for _, j := range r.jobs {
		next <- j
	}
	close(next)
	wg.Wait()

	a.mu.Lock()
	r.active = false
	var ok, failed int
	for _, j := range r.jobs {
		switch j.Status {
		case "done":
			ok++
		case "failed", "skipped":
			failed++
		}
	}
	cost := r.cost()
	a.mu.Unlock()
	text := fmt.Sprintf("%d pictures finished, about $%.2f", ok, cost)
	if ok == 1 {
		text = fmt.Sprintf("1 picture finished, about $%.2f", cost)
	}
	if failed > 0 {
		text += fmt.Sprintf(". %d not finished, see the list", failed)
	}
	a.setNotice(text + ".")
}

// claim marks a job as running, unless the run was stopped, the account does not work or the
// budget is used up. It counts real costs so far plus the forecast of all running jobs.
// pm:costs.limit=An amount, one per ref:pm:runs.run and one per month. PicMend starts nothing that would pass it, but a picture that costs more
// pm:+=than expected can still go over it. Checked with the ref:pm:costs.forecast before the start
// pm:+=and again before every ref:pm:runs.job. The settings and some messages say budget. Not the limit or the credit at the provider, which protects the key itself.
func (a *App) claim(ctx context.Context, r *run, j *Job, broken map[string]string, spentBefore float64, c store.Config) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	committed := j.price
	for _, k := range r.jobs {
		if k.Status == "running" {
			committed += k.price
		}
		committed += k.CostUSD
	}
	switch {
	case ctx.Err() != nil:
		j.Status = "stopped"
	case broken[j.model.Provider] != "":
		j.Status, j.Error = "skipped", broken[j.model.Provider]
	case committed > c.RunLimitUSD+1e-9 || spentBefore+committed > c.MonthLimitUSD+1e-9:
		j.Status, j.Error = "skipped", "Your budget is used up."
	default:
		j.Status, j.started = "running", time.Now()
		return true
	}
	return false
}

func isAccountError(text string) bool {
	return strings.Contains(text, "rejected the key") || strings.Contains(text, "not enough credit")
}

func (a *App) do(ctx context.Context, j *Job, p provider.Provider, up *upload, c store.Config, r *run) {
	up.once.Do(func() { up.data, up.width, up.height, up.err = imaging.UploadCopy(j.source, c.MaxUploadSide) })
	var res provider.Result
	err := up.err
	if err == nil {
		res, err = p.Run(ctx, provider.Request{Model: j.model, Prompt: j.prompt, JPEG: up.data, Width: up.width, Height: up.height})
	}
	cost, exact := res.CostUSD, res.CostUSD > 0
	file := ""
	if err == nil {
		if !exact {
			cost = j.price
		}
		if file, err = saveResult(res.Image, j.base, j.source); err != nil {
			// Never lose a picture that was paid for.
			// pm:operation.rescued=A paid ref:pm:photos.ai-result that could not be saved next to its ref:pm:runs.source, so it is in the folder `rescued` of the
			// pm:+=ref:pm:operation.app-data. Its cost counts, but its ref:pm:runs.job has failed, so the same order would pay again.
			rescue := filepath.Join(a.store.Dir, "rescued")
			if os.MkdirAll(rescue, 0o700) == nil {
				if f, rerr := saveResult(res.Image, filepath.Join(rescue, filepath.Base(j.base)), j.source); rerr == nil {
					err = fmt.Errorf("the folder of the photo cannot be written to. The picture was saved as %s", f)
				}
			}
		}
	}
	seconds := time.Since(j.started).Seconds()
	notes := res.Notes
	if err == nil && j.order.Details && !(j.order.Mode == catalog.Restore && j.model.NoColorFix) {
		if _, derr := makeDetails(j.source, file, j.order.Mode); derr != nil {
			notes = append(notes, "No original-details version: "+derr.Error()+".")
		}
	}

	e := store.Entry{
		Time: time.Now(), Photo: j.original, Model: j.model.ID, Mode: string(j.order.Mode), Scene: j.order.SceneID,
		Prompt: j.prompt, Key: j.key, Status: "done", Seconds: math.Round(seconds*10) / 10,
		CostUSD: math.Round(cost*1e5) / 1e5, Exact: exact, RemoteID: res.RemoteID, File: file,
	}
	if err != nil {
		e.Status, e.Error = "failed", err.Error()
		if errors.Is(err, context.Canceled) {
			e.Status, e.Error = "stopped", ""
		}
	}
	if herr := a.store.Add(e); herr != nil {
		notes = append(notes, "The history could not be saved: "+herr.Error())
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	j.Status, j.Error, j.Seconds, j.CostUSD, j.Notes = e.Status, e.Error, e.Seconds, e.CostUSD, strings.Join(notes, " ")
	if e.Status == "done" {
		// The forecast learns from this run.
		start, _ := modelByID(j.ModelID)
		expected := a.store.Seconds(j.ModelID, start.Seconds)
		for _, k := range r.jobs {
			if k.ModelID == j.ModelID && k.Status == "queued" {
				k.expected = expected
			}
		}
	}
}

func (r *run) cost() float64 {
	var sum float64
	for _, j := range r.jobs {
		sum += j.CostUSD
	}
	return sum
}

func progress(elapsed, expected float64) float64 {
	x := elapsed / max(expected, 0.5)
	if x < 0.85 {
		return x
	}
	// Slower than usual: keep moving, but never pretend to be finished.
	return 0.85 + 0.13*(1-math.Exp(-(x-0.85)*1.5))
}

// remaining estimates the seconds until all jobs are finished.
func remaining(jobs []*Job, parallel int, now time.Time) float64 {
	workers := make([]float64, max(1, parallel))
	i := 0
	for _, j := range jobs {
		if j.Status == "running" {
			left := max(j.expected-now.Sub(j.started).Seconds(), 2)
			workers[i%len(workers)] += left
			i++
		}
	}
	for _, j := range jobs {
		if j.Status == "queued" {
			free := 0
			for k := range workers {
				if workers[k] < workers[free] {
					free = k
				}
			}
			workers[free] += j.expected
		}
	}
	return slices.Max(workers)
}

func (r *run) state(now time.Time) *RunState {
	st := &RunState{Active: r.active, CostUSD: r.cost(), Jobs: make([]Job, len(r.jobs))}
	var sum, total float64
	for i, j := range r.jobs {
		c := *j
		switch c.Status {
		case "queued":
			c.Progress = 0
		case "running":
			c.Seconds = now.Sub(j.started).Seconds()
			c.Progress = progress(c.Seconds, j.expected)
		default:
			c.Progress = 1
		}
		st.Jobs[i] = c
		sum += c.Progress * j.expected
		total += j.expected
	}
	if total > 0 {
		st.Progress = sum / total
	}
	if r.active {
		st.Left = remaining(r.jobs, r.parallel, now)
	}
	return st
}

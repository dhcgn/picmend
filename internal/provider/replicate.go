package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"picmend/internal/catalog"
)

// Replicate runs models on replicate.com.
type Replicate struct {
	client
	Base string
	Poll time.Duration

	mu     sync.Mutex
	schema map[string]*modelInfo
}

// NewReplicate returns a provider for the given API token.
func NewReplicate(token string) *Replicate {
	return &Replicate{client: newClient("Replicate", token), Base: "https://api.replicate.com/v1", Poll: 2 * time.Second, schema: map[string]*modelInfo{}}
}

type property struct {
	Enum  []any      `json:"enum"`
	Ref   string     `json:"$ref"`
	AllOf []property `json:"allOf"`
	AnyOf []property `json:"anyOf"`
}

type modelInfo struct {
	LatestVersion struct {
		ID     string `json:"id"`
		Schema struct {
			Components struct {
				Schemas map[string]struct {
					Enum       []any               `json:"enum"`
					Required   []string            `json:"required"`
					Properties map[string]property `json:"properties"`
				} `json:"schemas"`
			} `json:"components"`
		} `json:"openapi_schema"`
	} `json:"latest_version"`
}

func (r *Replicate) info(ctx context.Context, id string) (*modelInfo, error) {
	r.mu.Lock()
	known := r.schema[id]
	r.mu.Unlock()
	if known != nil {
		return known, nil
	}
	data, err := r.send(ctx, http.MethodGet, r.Base+"/models/"+id, "", nil, nil)
	if err != nil {
		return nil, err
	}
	info := new(modelInfo)
	if err := json.Unmarshal(data, info); err != nil {
		return nil, fmt.Errorf("Replicate sent an unreadable model description: %w", err)
	}
	r.mu.Lock()
	r.schema[id] = info
	r.mu.Unlock()
	return info, nil
}

func (i *modelInfo) allowed(p property) []any {
	if len(p.Enum) > 0 {
		return p.Enum
	}
	for _, q := range slices.Concat([]property{p}, p.AllOf, p.AnyOf) {
		if q.Ref != "" {
			name := q.Ref[strings.LastIndex(q.Ref, "/")+1:]
			if s := i.LatestVersion.Schema.Components.Schemas[name]; len(s.Enum) > 0 {
				return s.Enum
			}
		}
	}
	return nil
}

// input adapts our settings to what the model accepts today.
func (i *modelInfo) input(m catalog.Model, prompt string) (map[string]any, []string, error) {
	in := maps.Clone(m.Input)
	if in == nil {
		in = map[string]any{}
	}
	if m.Prompt {
		in["prompt"] = prompt
	}
	schema := i.LatestVersion.Schema.Components.Schemas["Input"]
	if len(schema.Properties) == 0 {
		return in, []string{"The settings could not be checked in advance."}, nil
	}
	if _, ok := schema.Properties[m.ImageKey]; !ok {
		return nil, nil, fmt.Errorf("%s has changed: the field %q no longer exists", m.Label, m.ImageKey)
	}
	var notes []string
	for _, key := range slices.Sorted(maps.Keys(in)) {
		p, ok := schema.Properties[key]
		if !ok {
			if key == "prompt" {
				return nil, nil, fmt.Errorf("%s has changed: it no longer accepts a prompt", m.Label)
			}
			delete(in, key)
			notes = append(notes, fmt.Sprintf("Setting %q no longer exists and was left out.", key))
			continue
		}
		allowed := i.allowed(p)
		if len(allowed) == 0 || slices.ContainsFunc(allowed, func(v any) bool { return fmt.Sprint(v) == fmt.Sprint(in[key]) }) {
			continue
		}
		replaced := false
		if key == "output_format" {
			for _, f := range []string{"jpeg", "png"} {
				if slices.Contains(allowed, any(f)) {
					in[key], replaced = f, true
					break
				}
			}
		}
		if !replaced {
			notes = append(notes, fmt.Sprintf("Value %q for %q is no longer allowed, the model's default was used. The price can differ.", fmt.Sprint(in[key]), key))
			delete(in, key)
		}
	}
	for _, req := range schema.Required {
		if _, ok := in[req]; !ok && req != m.ImageKey {
			return nil, nil, fmt.Errorf("%s has changed: it needs a new setting %q", m.Label, req)
		}
	}
	return in, notes, nil
}

// Check tests the token and the model settings. It is free.
func (r *Replicate) Check(ctx context.Context, m catalog.Model) error {
	info, err := r.info(ctx, m.ID)
	if err != nil {
		return err
	}
	if m.Community && info.LatestVersion.ID == "" {
		return fmt.Errorf("%s has no usable version", m.Label)
	}
	_, _, err = info.input(m, "check")
	return err
}

type prediction struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Error  any             `json:"error"`
	Output json.RawMessage `json:"output"`
}

// Run uploads the photo, waits for the result, downloads it and deletes the upload.
func (r *Replicate) Run(ctx context.Context, req Request) (res Result, err error) {
	info, err := r.info(ctx, req.Model.ID)
	if err != nil {
		return res, err
	}
	in, notes, err := info.input(req.Model, req.Prompt)
	if err != nil {
		return res, err
	}
	res.Notes = notes

	fileID, fileURL, err := r.upload(ctx, req.JPEG)
	if err != nil {
		return res, err
	}
	defer r.background(http.MethodDelete, "/files/"+url.PathEscape(fileID))

	if req.Model.ImageList {
		in[req.Model.ImageKey] = []string{fileURL}
	} else {
		in[req.Model.ImageKey] = fileURL
	}
	body := map[string]any{"input": in}
	target := r.Base + "/models/" + req.Model.ID + "/predictions"
	if req.Model.Community {
		body["version"] = info.LatestVersion.ID
		target = r.Base + "/predictions"
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return res, err
	}
	data, err := r.send(ctx, http.MethodPost, target, "application/json", payload, map[string]string{"Cancel-After": "10m"})
	if err != nil {
		return res, err
	}
	var p prediction
	if err = json.Unmarshal(data, &p); err != nil {
		return res, fmt.Errorf("Replicate sent an unreadable answer: %w", err)
	}
	res.RemoteID = p.ID

	deadline := time.Now().Add(12 * time.Minute)
	failures := 0
	for !slices.Contains([]string{"succeeded", "failed", "canceled", "aborted"}, p.Status) {
		if time.Now().After(deadline) {
			return res, errors.New("no result after 12 minutes")
		}
		if err = r.wait(ctx, r.Poll); err != nil {
			r.background(http.MethodPost, "/predictions/"+url.PathEscape(res.RemoteID)+"/cancel")
			return res, err
		}
		data, err = r.send(ctx, http.MethodGet, r.Base+"/predictions/"+url.PathEscape(res.RemoteID), "", nil, nil)
		if err == nil {
			err = json.Unmarshal(data, &p)
		}
		if err != nil && ctx.Err() == nil {
			if failures++; failures >= 5 {
				return res, err
			}
			continue
		}
		failures = 0
	}
	if p.Status != "succeeded" {
		reason := "no reason given"
		if p.Error != nil {
			reason = fmt.Sprint(p.Error)
		}
		return res, fmt.Errorf("%s: %s", p.Status, reason)
	}
	out, err := firstOutput(p.Output)
	if err != nil {
		return res, err
	}
	res.Image, err = r.download(ctx, out)
	return res, err
}

func firstOutput(raw json.RawMessage) (string, error) {
	var one string
	if json.Unmarshal(raw, &one) == nil && one != "" {
		return one, nil
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil && len(many) > 0 && many[0] != "" {
		return many[0], nil
	}
	return "", errNoImage
}

func (r *Replicate) upload(ctx context.Context, jpg []byte) (id, fileURL string, err error) {
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	// Neutral name for privacy.
	if err = writeFile(form, "content", "photo.jpg", jpg); err != nil {
		return "", "", err
	}
	if err = form.Close(); err != nil {
		return "", "", err
	}
	data, err := r.send(ctx, http.MethodPost, r.Base+"/files", form.FormDataContentType(), buf.Bytes(), nil)
	if err != nil {
		return "", "", err
	}
	var f struct {
		ID   string `json:"id"`
		URLs struct {
			Get string `json:"get"`
		} `json:"urls"`
	}
	if err = json.Unmarshal(data, &f); err != nil || f.URLs.Get == "" {
		return "", "", errors.New("Replicate did not accept the photo")
	}
	return f.ID, f.URLs.Get, nil
}

func writeFile(form *multipart.Writer, field, name string, jpg []byte) error {
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, field, name))
	h.Set("Content-Type", "image/jpeg")
	part, err := form.CreatePart(h)
	if err == nil {
		_, err = part.Write(jpg)
	}
	return err
}

func (r *Replicate) download(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	c := r.client
	base, _ := url.Parse(r.Base)
	// The token goes only to Replicate itself.
	own := u.Scheme == base.Scheme && (u.Host == base.Host || u.Host == "replicate.delivery" || strings.HasSuffix(u.Host, ".replicate.delivery"))
	for attempt := 1; ; attempt++ {
		var data []byte
		if own {
			data, err = c.send(ctx, http.MethodGet, address, "", nil, nil)
		} else {
			data, err = fetch(ctx, c.http, address)
		}
		if err == nil || attempt >= 4 || ctx.Err() != nil {
			return data, err
		}
		if err := c.wait(ctx, time.Duration(attempt)*2*time.Second); err != nil {
			return nil, err
		}
	}
}

func fetch(ctx context.Context, c *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with error %d", resp.StatusCode)
	}
	var buf bytes.Buffer
	_, err = buf.ReadFrom(resp.Body)
	return buf.Bytes(), err
}

// background sends a cleanup request that also works after the user has stopped the run.
func (r *Replicate) background(method, path string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, _ = r.send(ctx, method, r.Base+path, "", nil, nil)
}

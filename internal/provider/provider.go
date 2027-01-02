// Package provider talks to Replicate and OpenAI.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"picmend/internal/catalog"
)

// Request is one picture for one model.
type Request struct {
	Model         catalog.Model
	Prompt        string
	JPEG          []byte
	Width, Height int
}

// Result is the finished picture.
type Result struct {
	Image    []byte
	CostUSD  float64 // ref:pm:costs.exact, or 0 if the provider does not report it
	RemoteID string
	Notes    []string
}

// Provider runs a request. It must not repeat a request that may already have cost money.
type Provider interface {
	Run(ctx context.Context, req Request) (Result, error)
	// Check tests key and model without any cost.
	Check(ctx context.Context, m catalog.Model) error
}

// StatusError is an error answer of a provider.
type StatusError struct {
	Status int
	Detail string
}

func (e *StatusError) Error() string { return e.Detail }

type client struct {
	http *http.Client
	key  string
	name string
	wait func(ctx context.Context, d time.Duration) error
}

func newClient(name, key string) client {
	return client{http: &http.Client{Timeout: 10 * time.Minute}, key: key, name: name, wait: sleep}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// send makes one request. Only "429 too many requests" is repeated, because then nothing
// was started. Everything else is not, so that nothing is paid twice (ref:pm:runs.never-pay-twice).
func (c client) send(ctx context.Context, method, url, contentType string, body []byte, header map[string]string) ([]byte, error) {
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("no connection to %s: %w", c.name, err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("the answer from %s was cut off: %w", c.name, err)
		}
		if resp.StatusCode < 300 {
			return data, nil
		}
		text := string(data)
		noMoney := strings.Contains(text, "insufficient_quota") || strings.Contains(text, "billing") || strings.Contains(text, "spend")
		if resp.StatusCode == http.StatusTooManyRequests && !noMoney && attempt < 6 {
			seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			if seconds <= 0 || seconds > 120 {
				seconds = 10
			}
			if err := c.wait(ctx, time.Duration(seconds)*time.Second); err != nil {
				return nil, err
			}
			continue
		}
		return nil, &StatusError{resp.StatusCode, c.explain(resp.StatusCode, data)}
	}
}

func (c client) explain(status int, data []byte) string {
	detail := strings.TrimSpace(string(data))
	var parsed struct {
		Detail string          `json:"detail"`
		Error  json.RawMessage `json:"error"`
	}
	if json.Unmarshal(data, &parsed) == nil {
		var inner struct {
			Message string `json:"message"`
		}
		if parsed.Detail != "" {
			detail = parsed.Detail
		} else if json.Unmarshal(parsed.Error, &inner) == nil && inner.Message != "" {
			detail = inner.Message
		}
	}
	if len(detail) > 400 {
		detail = detail[:400]
	}
	switch status {
	case http.StatusUnauthorized:
		return c.name + " rejected the key. Check it in the settings."
	case http.StatusPaymentRequired:
		return c.name + ": not enough credit. " + detail
	}
	return fmt.Sprintf("%s answered with error %d: %s", c.name, status, detail)
}

var errNoImage = errors.New("the model returned no picture")

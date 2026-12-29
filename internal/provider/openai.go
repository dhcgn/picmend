package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"mime/multipart"
	"net/http"
	"slices"

	"picmend/internal/catalog"
)

// OpenAI runs GPT Image models directly at OpenAI.
type OpenAI struct {
	client
	Base string
}

// NewOpenAI returns a provider for the given API key.
func NewOpenAI(key string) *OpenAI {
	return &OpenAI{client: newClient("OpenAI", key), Base: "https://api.openai.com/v1"}
}

// USD per 1 million tokens, December 2026.
const (
	priceImageIn  = 8.0
	priceTextIn   = 5.0
	priceImageOut = 30.0
)

// Check tests the key. It is free.
func (o *OpenAI) Check(ctx context.Context, m catalog.Model) error {
	_, err := o.send(ctx, http.MethodGet, o.Base+"/models/"+m.APIName, "", nil, nil)
	var status *StatusError
	if errors.As(err, &status) && status.Status == http.StatusForbidden {
		return nil // a restricted key may edit pictures but not read the model list
	}
	return err
}

// Size finds the size of about 4 megapixels closest to the shape of the photo.
// OpenAI needs multiples of 16.
func Size(width, height int) (string, error) {
	r := float64(width) / float64(height)
	scale := math.Sqrt(4e6 / float64(width*height))
	best, bestError := "", math.Inf(1)
	for step := -6; step <= 6; step++ {
		w := 16 * (int(math.Round(float64(width)*scale/16)) + step)
		h := 16 * int(math.Round(float64(w)/r/16))
		if w < 16 || h < 16 || w > 3840 || h > 3840 {
			continue
		}
		e := math.Abs(float64(w)/float64(h)/r-1) + 0.0001*math.Abs(float64(step))
		if e < bestError {
			best, bestError = fmt.Sprintf("%dx%d", w, h), e
		}
	}
	if best == "" || r > 3 || r < 1./3 {
		return "", errors.New("OpenAI does not accept photos this long and narrow")
	}
	return best, nil
}

// Run edits the photo and returns the picture with the real cost.
func (o *OpenAI) Run(ctx context.Context, req Request) (res Result, err error) {
	size, err := Size(req.Width, req.Height)
	if err != nil {
		return res, err
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	fields := map[string]any{"model": req.Model.APIName, "prompt": req.Prompt, "size": size}
	maps.Copy(fields, req.Model.Input)
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		if err = form.WriteField(k, fmt.Sprint(fields[k])); err != nil {
			return res, err
		}
	}
	if err = writeFile(form, "image[]", "photo.jpg", req.JPEG); err != nil {
		return res, err
	}
	if err = form.Close(); err != nil {
		return res, err
	}
	data, err := o.send(ctx, http.MethodPost, o.Base+"/images/edits", form.FormDataContentType(), buf.Bytes(), nil)
	if err != nil {
		return res, err
	}
	var answer struct {
		Data []struct {
			B64 string `json:"b64_json"`
		} `json:"data"`
		Usage struct {
			Output  float64 `json:"output_tokens"`
			Details struct {
				Image float64 `json:"image_tokens"`
				Text  float64 `json:"text_tokens"`
			} `json:"input_tokens_details"`
		} `json:"usage"`
	}
	if err = json.Unmarshal(data, &answer); err != nil {
		return res, fmt.Errorf("OpenAI sent an unreadable answer: %w", err)
	}
	u := answer.Usage
	res.CostUSD = (u.Details.Image*priceImageIn + u.Details.Text*priceTextIn + u.Output*priceImageOut) / 1e6
	if len(answer.Data) == 0 || answer.Data[0].B64 == "" {
		return res, errNoImage
	}
	res.Image, err = base64.StdEncoding.DecodeString(answer.Data[0].B64)
	return res, err
}

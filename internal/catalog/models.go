// Package catalog holds the AI models and the prompts.
package catalog

import "strings"

// Mode is what an AI model is asked to do.
// pm:prompts.mode=What the model is asked to do: restore or colorize. Not every model can do both.
type Mode string

const (
	Restore  Mode = "restore"
	Colorize Mode = "colorize"
)

// Model describes one AI model. Prices and times are start values: prices can be
// changed in the settings, times adapt to the real runs.
type Model struct {
	ID       string  `json:"id"` // owner/name, also used in file names
	Label    string  `json:"label"`
	Provider string  `json:"provider"` // "replicate" or "openai"
	PriceUSD float64 `json:"priceUsd"` // per picture, 0 = unknown
	Seconds  float64 `json:"seconds"`
	Restores bool    `json:"restores"`
	Colors   bool    `json:"colorizes"`
	Default  bool    `json:"default"`
	Prompt   bool    `json:"takesPrompt"`
	Hint     string  `json:"hint"`

	// NoColorFix: the model does not correct colors, so there is no original-details version.
	NoColorFix bool `json:"-"`
	// FixedShapes: the model only makes pictures in fixed proportions.
	FixedShapes bool `json:"-"`

	Community bool           `json:"-"` // Replicate community model, needs a version ID
	APIName   string         `json:"-"` // OpenAI model name
	ImageKey  string         `json:"-"`
	ImageList bool           `json:"-"`
	Input     map[string]any `json:"-"`
}

// Slug is the model name as used in file names.
func (m Model) Slug() string { return strings.ReplaceAll(m.ID, "/", "_") }

// Models returns all models in display order.
func Models() []Model {
	return []Model{
		{
			ID: "google/nano-banana-pro", Label: "Nano Banana Pro", Provider: "replicate",
			PriceUSD: 0.15, Seconds: 28, Restores: true, Colors: true, Default: true, Prompt: true, FixedShapes: true,
			Hint: "Kept faces closest to the original in our test", ImageKey: "image_input", ImageList: true,
			Input: map[string]any{"resolution": "2K", "aspect_ratio": "match_input_image", "output_format": "jpg"},
		},
		{
			ID: "google/nano-banana-2.1", Label: "Nano Banana 2.1", Provider: "replicate",
			PriceUSD: 0.07, Seconds: 28, Restores: true, Colors: true, Default: true, Prompt: true, FixedShapes: true,
			Hint: "Careful, but leaves more scratches", ImageKey: "image_input", ImageList: true,
			Input: map[string]any{"resolution": "2K", "aspect_ratio": "match_input_image", "output_format": "jpg"},
		},
		{
			ID: "black-forest-labs/flux-3.1-image", Label: "FLUX 3.1", Provider: "replicate",
			PriceUSD: 0.06, Seconds: 11, Restores: true, Colors: true, Default: true, Prompt: true,
			Hint: "Fast and clean, can remove small things", ImageKey: "images", ImageList: true,
			Input: map[string]any{"mode": "quality", "resolution": "4MP", "aspect_ratio": "match_first_image", "output_format": "jpg"},
		},
		{
			ID: "bytedance/seedream-5-pro", Label: "Seedream 5 Pro", Provider: "replicate",
			PriceUSD: 0.09, Seconds: 105, Restores: true, Colors: true, Default: true, Prompt: true,
			Hint: "Slow, can invent fabric texture", ImageKey: "image_input", ImageList: true,
			Input: map[string]any{"size": "2K", "aspect_ratio": "match_input_image", "output_format": "jpg"},
		},
		{
			ID: "openai/gpt-image-2.6-sunburst", Label: "GPT Image Sunburst", Provider: "openai",
			PriceUSD: 0.085, Seconds: 34, Restores: true, Colors: true, Default: true, Prompt: true,
			Hint: "Very sharp, but redraws small faces", APIName: "gpt-image-2.6-sunburst",
			Input: map[string]any{"quality": "high", "output_format": "jpeg", "output_compression": "95"},
		},
		{
			ID: "piddnad/ddcolor", Label: "DDColor", Provider: "replicate",
			PriceUSD: 0.001, Seconds: 5, Colors: true, Default: true, Community: true,
			Hint: "Made only for colorizing, very cheap", ImageKey: "image",
			Input: map[string]any{"model_size": "large"},
		},
		{
			ID: "flux-kontext-apps/restore-image", Label: "FLUX Kontext Restore", Provider: "replicate",
			PriceUSD: 0.04, Seconds: 7, Restores: true,
			Hint: "About 1 megapixel, drew new eyelashes in our test", ImageKey: "input_image",
			Input: map[string]any{"output_format": "jpg"},
		},
		{
			ID: "topazlabs/dust-and-scratch-v2", Label: "Topaz Dust & Scratch", Provider: "replicate",
			Seconds: 45, Restores: true, NoColorFix: true,
			Hint: "Dust only, very smooth and small in our test", ImageKey: "image",
			Input: map[string]any{"output_format": "jpg"},
		},
		{
			ID: "sczhou/codeformer", Label: "CodeFormer", Provider: "replicate",
			PriceUSD: 0.003, Seconds: 4, Restores: true, NoColorFix: true, Community: true,
			Hint: "Rebuilds faces, for private use only", ImageKey: "image",
			Input: map[string]any{"codeformer_fidelity": 0.8, "upscale": 1, "background_enhance": false, "face_upsample": false},
		},
	}
}

// Can reports whether the model supports the mode.
func (m Model) Can(mode Mode) bool {
	if mode == Colorize {
		return m.Colors
	}
	return m.Restores
}

// fixedShapes are the proportions Nano Banana can make. For 3:2 and 16:9 these are the real
// sizes it returned at 2K: 2528x1696 and 2752x1536.
var fixedShapes = []float64{1, 1696. / 2528, 2528. / 1696, 3. / 4, 4. / 3, 4. / 5, 5. / 4, 1536. / 2752, 2752. / 1536, 21. / 9}

// ChangesShape reports whether the model would crop or stretch a photo of this size.
func (m Model) ChangesShape(width, height int) bool {
	if !m.FixedShapes || width <= 0 || height <= 0 {
		return false
	}
	r := float64(width) / float64(height)
	for _, s := range fixedShapes {
		if d := s/r - 1; d < 0.03 && d > -0.03 {
			return false
		}
	}
	return true
}

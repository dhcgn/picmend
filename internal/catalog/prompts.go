package catalog

import "strings"

// Scene adapts the restoration prompt to a kind of photo.
// pm:prompts.scene=A kind of photo, such as "Faded, purple tint", and the text about it in the ref:pm:prompts.prompt. The user can add own ones.
// pm:+=The built-in ref:pm:prompts.rules for colorizing do not use it. The interface calls it kind of photo. The code also uses the type `Scene` for the rules.
type Scene struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Hint     string `json:"hint"`
	Text     string `json:"text"`
	Original string `json:"original,omitempty"` // built-in text, if the user can change it
	Custom   bool   `json:"custom"`
}

// Scenes returns the built-in scenes. The texts name no objects on purpose: a prompt
// that named objects made a model add objects that were not in the photo.
func Scenes() []Scene {
	return []Scene{
		{
			ID: "general", Label: "Most photos", Hint: "Corrects only what is really wrong. A good start if you are not sure",
			Text: "Correct color and contrast only where they are really wrong, and only as much as needed. What already looks right stays unchanged. " +
				"If the whole photo has a color cast from aging, film or flash, remove it, whatever its color, until whites and greys are neutral and skin looks natural. Colored light that belongs to the scene stays. " +
				"If the photo is faded, with grey blacks and dull whites, restore the lost contrast. If the contrast is already strong, do not increase it. " +
				"Do not make bright areas brighter or dark areas darker. Overexposed and very dark areas without detail stay without detail. " +
				"Strong colors stay strong, and muted colors do not become vivid.",
		},
		{
			ID: "purple", Label: "Faded, purple tint", Hint: "Typical for color prints from the 1970s and 1980s",
			Text: "Remove the purple and magenta color cast caused by aging, especially in dark areas and hair. Restore neutral whites, neutral blacks and natural skin and hair colors. Restore the contrast that was lost through fading.",
		},
		{
			ID: "cast", Label: "Faded, other tint", Hint: "Yellow, orange, green or blue",
			Text: "Remove the overall color cast caused by aging, whatever its color. Restore neutral whites, neutral blacks and natural skin and hair colors. Restore the contrast that was lost through fading. Everything that is really strongly colored keeps its strong color.",
		},
		{
			ID: "good", Label: "Colors are fine", Hint: "Slides and newer prints: only clean, hardly touch the colors",
			Text: "The colors are mostly fine. Correct only a slight color cast that is really there. Strong colors stay strong.",
		},
		{
			ID: "bw", Label: "Black and white", Hint: "Cleans the photo and keeps it black and white",
			Text: "Keep the photo black and white, in its original tone. Do not add any color. Restore the contrast that was lost through fading.",
		},
		{
			ID: "people", Label: "Group with small faces", Hint: "Reminds the model not to guess faces",
			Text: "Correct a color cast and fading only if they are really there. The faces are small and unclear. Leave every face exactly as unclear as it is, with the same shape and proportions. Do not make faces sharper.",
		},
	}
}

const rules = `Everything else must stay identical, as if the result were laid exactly over the input:
- Every object and every mark on people that is visible in the input must also be in the result, even if it is small, unclear, partly hidden or cut off by the edge of the picture. Remove nothing from the scene.
- Nothing may appear in the result that is not visible in the input. Add nothing.
- Keep every face, expression, skin texture, body, hand, hair, fabric, background and any text exactly as it is, in the same position and with the same framing.
- Where the input is blurred, soft or grainy, leave it blurred, soft or grainy. Do not guess or draw missing detail.`

// KindMark is the place for the text of the scene.
const KindMark = "{kind}"

// Rules returns the complete prompts, one per mode. The ID is the mode.
// pm:prompts.rules=The text around the ref:pm:prompts.scene, one per ref:pm:prompts.mode: what the model may do, and that it must add and remove nothing.
// pm:+=The scene goes in place of `{kind}`. The user can change the rules. The constant `rules` is only the part that both modes share.
func Rules() []Scene {
	return []Scene{
		{ID: string(Restore), Label: "Rules for restoring", Hint: "Used for every restoration. " + KindMark + " is replaced with the text of the chosen kind of photo.", Text: restore},
		{ID: string(Colorize), Label: "Rules for colorizing", Hint: "Used for every colorized photo.", Text: colorize},
	}
}

const restore = `Clean and correct this scan of an old photo. This is archival conservation, not a creative edit.

Make ONLY these changes:
- ` + KindMark + `
- Remove dust specks, scratches and stains that lie on the surface of the photo.

` + rules + `
- Do not sharpen, smooth, retouch, beautify, relight, crop, rotate or modernize.

If you are not sure whether something is damage on the paper or a real part of the scene, leave it unchanged.
If the input is black and white, keep it black and white.`

const colorize = `Colorize this black and white photograph.

Make ONLY this change: add natural, realistic color to what is already visible.
- Natural skin with small variations, realistic hair, believable materials.
- Restrained, slightly muted colors, like a well-kept color print from the time of the photo. No vivid modern colors and no overall yellow, sepia or blue tint.
- What is white stays white, and what is black stays black.
- If the real color of something cannot be known, choose a plain, muted and plausible color.
- Colors must stay inside the edges of each object.

` + rules + `
- Keep brightness, contrast, blur and grain.
- Do not repair, sharpen, smooth, retouch, beautify, relight, crop, rotate or modernize.`

// Prompt builds what the AI gets: the rules with the scene, and the user's note at the end.
// pm:prompts.prompt=The complete text that a model gets: ref:pm:prompts.rules with ref:pm:prompts.scene and ref:pm:prompts.note. Some models take no prompt.
//
// pm:prompts.note=What the user writes about the photos of one ref:pm:runs.order, such as known colors. It comes at the end of the ref:pm:prompts.prompt.
// pm:+=Not the same as `Notes` of a job, which are messages from PicMend.
func Prompt(rules, scene Scene, note string) string {
	p := strings.ReplaceAll(rules.Text, KindMark, strings.TrimSpace(scene.Text))
	if note = strings.TrimSpace(note); note == "" {
		return p
	}
	if rules.ID == string(Colorize) {
		return p + "\n\nKnown facts about this photo, use these colors: " + note
	}
	return p + "\n\nAbout this photo: " + note
}

# PicMend

Restores and colorizes old photos with several AI models at once and compares the results.

## Start

Run `bin\PicMend.exe`. It needs Windows 10 or 11 with the WebView2 runtime, which is part of Windows 11.

1. Open **Settings** and add a Replicate token, an OpenAI key, or both. Read [Keys and budget](docs/keys-and-budget.md) first.
2. Drop photos or a folder on the window. JPEG and PNG work. Results from the earlier PowerShell scripts appear with their originals.
3. Choose the kind of photo and the models. The button shows the forecast.
4. Compare, then pick the best version.

Test one or two photos with several models first. Then run the rest with the best model only: 100 photos with five models cost about $45, with one model about $6 to $15.

## What it does

| | |
|---|---|
| **Compare** | Slider, side by side, or all at once with the same zoom. Click a spot to see it enlarged in all versions. Hold Space for the original. |
| **AI result** | The model draws the whole picture again. It can add, remove or change things, above all small faces. |
| **Original details** | Your scan with only the colors of the AI result. Calculated on your computer, free. Nothing can be added or removed, but dust and scratches stay. |
| **Cost** | Forecast before each run, limits per run and month, real cost afterwards. |
| **Never pay twice** | The same photo with the same model and prompt is not run again, unless you ask for it. |
| **Screenshot** | The button or F8 saves the window as PNG and copies the path, for example for an AI agent. See below. |
| **Progress** | Starts with measured times for each model and learns from your runs. |

Originals are never changed. Results are saved next to them, with the date and title of the original:

```
old-photo.jpg                                               original
old-photo_google_nano-banana-pro_v1.jpg                     restored
old-photo_google_nano-banana-pro_v1_original-details.jpg    original details
old-photo_colorized_piddnad_ddcolor_c1.jpg                  colorized
```

If a photo folder cannot be written to, the picture is saved in `%APPDATA%\PicMend\rescued`.

## Screenshots for AI agents

An agent can take a screenshot of the running app itself, even if other windows are in front of it:

```powershell
.\bin\PicMend.exe --screenshot
```

The newest file in `%APPDATA%\PicMend\screenshots` is there about a second later. If PicMend is not running, the exit code is 1. If the window is minimized, no file appears. Screenshots show your photos and stay on your computer until you delete them.

## Files

`%APPDATA%\PicMend` contains `config.json` (settings and keys), `history.jsonl` (all runs with prompt and cost), `picks.json` (best versions) and `screenshots`.

## Privacy

Photos are sent to Replicate or OpenAI only when you start a run: as a copy without metadata and with a neutral file name. PicMend deletes the upload at Replicate after each picture. What the providers and model makers keep is up to their terms.

## Build

Needs Go 1.26 and Node 22 or newer:

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

`go run .\cmd\picmend-dev -demo C:\some\photos` shows the interface in a browser with simulated results, without any cost. The simulated files are really saved, so use copies.

[ARCHITECTURE.md](ARCHITECTURE.md) explains how it works and how to add a model.

| Folder | Content |
|---|---|
| `main.go` | Window, dialogs and drag and drop (Wails v3) |
| `internal/catalog` | Models and prompts. Add a new model here. |
| `internal/provider` | Replicate and OpenAI |
| `internal/imaging` | Resizing, metadata, original details |
| `internal/app` | Photos, forecast, budget, runs, interface API |
| `internal/store` | Settings, history, picks |
| `frontend` | Svelte and TypeScript |

## Git

No keys, photos or personal data belong in this repository. After cloning, turn on the check that refuses them, and use an author without a real email address:

```powershell
git config core.hooksPath .githooks
git config user.name PicMend
git config user.email picmend@example.invalid
```

The check looks for known kinds of keys, email addresses, user folders, photos and your own names. It cannot recognize every private text, so look at `git diff --staged` as well.

## Not finished yet

- Restore and colorize in one go. For now: restore, pick the best version, then choose Colorize. It starts from the picked version.
- AI information (model, prompt) in the metadata of the results. It is already in `history.jsonl`.
- Taking over the best model for a whole batch with one click.
- TIFF files.

# PicMend

[![Build](https://github.com/dhcgn/picmend/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/dhcgn/picmend/actions/workflows/build.yml)
[![Latest release](https://img.shields.io/github/v/release/dhcgn/picmend)](https://github.com/dhcgn/picmend/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/dhcgn/picmend/latest/PicMend-windows-amd64.exe?displayAssetName=false&label=downloads%20of%20latest)](https://github.com/dhcgn/picmend/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/dhcgn/picmend)](go.mod)
![Platform: Windows 10 and 11](https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-blue)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Restores and colorizes old photos with several AI models at once and compares the results.

![PicMend: the old scan on the left of the slider, the restored version on the right, and the same face in all versions below](docs/screenshots/main.webp)

*The pictures on this page show drawn sample photos with drawn results. They say nothing about how good a model is.*

> [!IMPORTANT]
> **Your photos leave your computer.** Every run sends the photos to Replicate or OpenAI. Only use PicMend if you trust these companies with your data, above all with your photos. The photos must also be allowed by their terms of use. You are responsible for what you send. See [Your photos and the AI providers](#your-photos-and-the-ai-providers).

## Start

Download [PicMend-windows-amd64.exe](https://github.com/dhcgn/picmend/releases/latest/download/PicMend-windows-amd64.exe) and start it. There is no installer. Put it in a folder where it can replace itself for updates, so not in `C:\Program Files`. It needs Windows 10 or 11 with the WebView2 runtime, which is part of Windows 11.

Windows may warn about an unknown publisher, because the program has no paid certificate. Only continue if you downloaded it from this page.

1. Open **Settings** in the **…** menu and add a [Replicate token](https://replicate.com/account/api-tokens), an [OpenAI key](https://platform.openai.com/api-keys), or both. Read [Keys and budget](docs/keys-and-budget.md) first.
2. Drop photos or a folder on the window. JPEG and PNG work. Results from the earlier PowerShell scripts appear with their originals.
3. Open **New run**, then choose the kind of photo and the models. The button shows the forecast.
4. Compare, then pick the best version.

Test one or two photos with several models first. Then run the rest with the best model only: 100 photos with five models cost about $45, with one model about $6 to $15.

![The panel for a new run, with the kind of photo, the models with their prices, and the forecast on the button](docs/screenshots/new-run.webp)

## What it does

| | |
|---|---|
| **Compare** | Slider, side by side, or all at once with the same zoom. Click a face, and the tiles below show it in every version. **Closer** enlarges it. Hold Space for the original. |
| **Blind test** | Shows the scan and one version without the name of the model. Every version appears twice, so you see how sure your answers are. With several photos selected, it compares the models across all of them. |
| **AI result** | The model draws the whole picture again. It can add, remove or change things, above all small faces. |
| **Original details** | Your scan with only the colors of the AI result. Calculated on your computer, free. Nothing can be added or removed, but dust and scratches stay. If you colorize a restored version, it is made from that version instead of the scan, including what the AI changed there. <!-- ref:pm:photos.original-details --> |
| **Cost** | Forecast before each run, limits per run and month, real cost afterwards. |
| **Never pay twice** | The same photo with the same model and prompt is not run again, unless you ask for it. |
| **Photo list** | Stays after closing PicMend. × on a photo takes it off, **Clear the list** in the **+** menu takes off all of them. Files, costs and paid results stay. |
| **Prompts** | **Prompts** in the **…** menu shows every text the AI gets. Each can be changed and reset, and you can add your own kinds of photos. |
| **Full screen** | F shows only the photo. ← → change the version and ↑ ↓ the photo, and all ways to compare work there too. Esc leaves it. |
| **More room** | The two buttons at the outer ends of the top bar hide the photo list (Ctrl+B) and the panel for new runs (N). |
| **Judging colors** | **Grey background** in the **…** menu is more neutral than the light one. |
| **Screenshot** | F8 or the **…** menu saves the window as PNG and copies the path, for example for an AI agent. See below. |
| **Version and updates** | The title bar shows the version, the commit and the build date. V or the **…** menu shows them too and installs a new release. |
| **Progress** | Starts with measured times for each model and learns from your runs. |

### Blind test

You see the scan and one new version, but not which model made it. Rate it with 1 to 5; Backspace goes back, Esc stops and shows the result.

![Blind test: the scan on the left, a new version on the right, and five answers below](docs/screenshots/blind-test.webp)

### Prompts

Every text that the AI gets can be read, changed and reset.

![The prompts window with the kinds of photos on the left and the text on the right](docs/screenshots/prompts.webp)

## Keyboard

PicMend works without a mouse. **?** shows this list in the app.

| Key | |
|---|---|
| ← → | Previous or next version, starting with the original |
| ↑ ↓ | Previous or next photo |
| 1, 2, 3 | Slider, side by side, all versions |
| F, F11 | Full screen on or off |
| Space | Hold to see the original |
| B | Pick as best, or undo it |
| D | Original details on or off |
| + − | Tiles closer or wider |
| Z | Real size or whole photo |
| Esc | Leave full screen or the chosen spot |
| T | Blind test |
| X, Ctrl+A | Select this photo for the run, select all or none |
| Del | Take this photo off the list. The file stays |
| Ctrl+O, Ctrl+Shift+O | Add photos, add a folder |
| N | Panel for new runs |
| Ctrl+B | Show or hide the photo list |
| P, S | Prompts, settings |
| G | Grey or light background |
| F8 | Screenshot |
| V | Version and updates |

Tab reaches everything else, and Enter presses it. No key starts a run directly, because a run costs money.

## Results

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

`%APPDATA%\PicMend` contains `config.json` (settings, keys and changed prompts), `photos.json` (photo list), `history.jsonl` (all runs with prompt and cost), `picks.json` (best versions) and `screenshots`.

## Your photos and the AI providers

PicMend itself collects nothing. But the AI models do not run on your computer, so every run sends data to other companies:

- **What is sent:** the photos of the run, as copies without metadata and with a neutral file name, and the prompt with your note.
- **Who gets it:** Replicate or OpenAI, depending on the models you choose. Replicate can pass it on to the company behind the model, for example Google, ByteDance or Black Forest Labs.
- **What they keep:** that is up to their terms. PicMend deletes the upload at Replicate after each picture, but it cannot check what happens there.
- **What stays here:** comparing, the blind test and original details run on your computer. Without a run, no photo is sent.

Released versions also ask GitHub for a new version when they start. This sends no photos and no settings, only the version number and, as with every web page, your IP address. You can turn it off under **Version and updates**. Nothing is installed until you press the button.

Before you start a run, be sure what you do:

- **Trust:** only send photos if you trust these companies with them. Think of the people in the photos, above all children, and ask them if you can.
- **Terms of use:** your photos must be allowed by the [Replicate terms](https://replicate.com/terms) and the [OpenAI usage policies](https://openai.com/policies/usage-policies/). The company behind a model can have its own terms, see its page at Replicate. A provider can refuse photos or block your account.
- **Rights:** only send photos that you are allowed to share.

You are responsible for what you send. This is not legal advice.

## Build

Needs Go 1.26 and Node 22 or newer:

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

GitHub builds the released versions. See [Releases and updates](docs/releases.md) for the setup.

`go run .\cmd\picmend-dev -demo C:\some\photos` shows the interface in a browser with simulated results, without any cost. The simulated files are really saved, so use copies.

[ARCHITECTURE.md](ARCHITECTURE.md) explains how it works and how to add a model. The [glossary](docs/GLOSSARY.md) explains the words.

| Folder | Content |
|---|---|
| `main.go`, `update.go` | Window, dialogs, drag and drop, updates (Wails v3) |
| `.github/workflows` | Tests, builds and releases on GitHub |
| `internal/catalog` | Models and prompts. Add a new model here. |
| `internal/provider` | Replicate and OpenAI |
| `internal/imaging` | Resizing, metadata, original details |
| `internal/app` | Photos, forecast, budget, runs, interface API |
| `internal/store` | Settings, photo list, history, picks |
| `internal/glossary` | Makes the glossary from comments |
| `frontend` | Svelte and TypeScript |

## Screenshots in this file

They are in `docs/screenshots`. If you replace them, use drawn photos: `picmend-dev -demo` with your own drawings, never real family photos. The Git check allows exactly these four files and refuses every other picture, but it cannot see what a picture shows.

## Not finished yet

- Restore and colorize in one go. For now: restore, pick the best version, then choose Colorize. It starts from the picked version.
- AI information (model, prompt) in the metadata of the results. It is already in `history.jsonl`.
- Taking over the best model for a whole batch with one click.
- TIFF files.

## License

[MIT](LICENSE). The font Instrument Sans inside the program has its own license, the [SIL Open Font License](https://github.com/Instrument/instrument-sans/blob/HEAD/OFL.txt).

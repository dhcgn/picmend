# Architecture

How PicMend is built and why. For using the app see [README.md](README.md), for keys and limits see [docs/keys-and-budget.md](docs/keys-and-budget.md), for publishing a version see [docs/releases.md](docs/releases.md). The words used here are explained in the [glossary](docs/GLOSSARY.md).

## Principles

These rules decide most questions in the code:

1. **Originals are never changed**, and no existing file is ever overwritten.
2. **Nothing is paid twice.** A request that may already have cost money is not repeated.
3. **A paid picture is never lost**, even if the photo folder cannot be written to.
4. **AI results are not trusted.** Comparing with the original is the main view, and `original-details` offers a version in which the AI cannot add or remove anything.
5. **The core knows nothing about the window.** It uses only Go's standard library and can be tested without Wails, keys or money.

## Overview

```mermaid
flowchart TB
    subgraph window["Desktop window (Wails v3, WebView2)"]
        ui["Svelte interface"]
    end
    main["main.go<br/>window, dialogs, file drop"]
    app["internal/app<br/>photos, forecast, runs, API"]
    catalog["internal/catalog<br/>models and prompts"]
    imaging["internal/imaging<br/>resize, EXIF, original details"]
    provider["internal/provider<br/>Replicate and OpenAI"]
    store["internal/store<br/>settings, history, picks"]
    cloud["Replicate and OpenAI"]
    photos[("Photo folders")]
    data[("AppData, folder PicMend")]

    ui -->|"/api/ requests inside the window"| main
    main --> app
    app --> catalog
    app --> imaging
    app --> provider
    app --> store
    provider --> cloud
    imaging --> photos
    store --> data
```

| Package | Task | Must not do |
|---|---|---|
| `main.go`, `capture_*.go` | Creates the window, opens dialogs, receives dropped files, takes screenshots, allows only one running instance | Contain logic |
| `update.go` | Connects the updater of Wails with the core | Decide when to update |
| `internal/app` | The program itself: list of photos and versions, forecast, budget, runs, progress, HTTP API | Import Wails |
| `internal/catalog` | Data: models with start prices and times, scenes, prompt texts | Access files or the network |
| `internal/imaging` | Works on pixels and JPEG headers | Know models or providers |
| `internal/provider` | Uploads, runs, downloads and cancels at Replicate and OpenAI | Decide about budget or file names |
| `internal/store` | Reads and writes the files in the app data folder | Know about runs in progress |
| `frontend` | Svelte and TypeScript, embedded in the program by `embed.go` | Calculate costs or build file names |
| `internal/glossary` | Collects the terms from the comments in [docs/GLOSSARY.md](docs/GLOSSARY.md) | Be changed here, it is a copy |
| `cmd/picmend-dev` | Shows the same interface in a browser, with simulated providers if wanted | Be part of the desktop app |

Inside the core, `app` uses the other four packages. `provider` and `store` use only `catalog`. `imaging` and `catalog` use none of the others.

## Interface and core

The interface talks to the core with ordinary HTTP requests below `/api/`. In the desktop app, Wails passes them on inside the process through `AssetOptions.Middleware`. **No network port is opened.**

| Request | Purpose |
|---|---|
| `GET /api/state` | Everything the interface shows, without the keys |
| `GET /api/image/{id}` | A picture on the list; `?side=` returns a smaller preview |
| `POST /api/plan` | Forecast for an order, free |
| `POST /api/run`, `/api/stop` | Start and stop a run |
| `POST /api/add`, `/api/remove`, `/api/clear` | Open a dialog and add photos; take photos off the list; empty the list |
| `POST /api/pick`, `/api/details` | Mark the best version; make a missing `original-details` version |
| `POST /api/settings` | Change settings, keys and prompts |
| `POST /api/check` | Test a key at the provider, free; saves nothing |
| `POST /api/screenshot` | Save a picture of the window and return its path |
| `POST /api/update` | Look for a new version, or install it and restart |
| `POST /api/show`, `/api/refresh` | Show a file in Explorer; look for new versions |

Errors are returned with status 422 and `{"error": "text for the user"}`.

The interface asks for the state every second, and every 350 ms during a run. If the answer has not changed, nothing is redrawn. There is one source of truth, the core, so closing a dialog or missing an event cannot leave the interface out of date.

Pictures are addressed by an ID made from their path. The core returns only files that are on its list, so the interface cannot read other files.

## A run

```mermaid
sequenceDiagram
    actor User
    participant UI as Interface
    participant App as internal/app
    participant Prov as internal/provider
    participant AI as Replicate or OpenAI
    participant Disk as Files

    UI->>App: plan(order)
    App-->>UI: jobs, cost, time, warnings
    User->>UI: starts the run
    UI->>App: run(order)
    App->>App: plan again, check limits and keys
    loop each job, several at once
        App->>App: claim: stopped? key rejected? budget left?
        App->>Prov: photo as JPEG without metadata, prompt
        Prov->>AI: check settings, upload, start, wait
        AI-->>Prov: picture
        Prov-->>App: picture, cost if known
        App->>Disk: result with EXIF of the original
        App->>Disk: original-details version
        App->>Disk: line in history.jsonl
    end
    App-->>UI: finished, total cost
```

- An **order** is photos × models plus mode, scene, note and options. `prepare` in `run.go` turns it into jobs. The forecast and the real run use the same function, so they cannot differ. <!-- ref:pm:runs.order --> <!-- ref:pm:costs.forecast -->
- A fixed number of workers (default 3) takes jobs from a channel.
- The upload copy of a photo is made once per run and released after its last job.
- A rejected key or missing credit skips all remaining jobs of that provider.
- Stopping cancels the context. The provider then also asks Replicate to cancel and deletes the upload.

Job states: `queued` → `running` → `done`, `failed` or `stopped`. A job can also go from `queued` directly to `skipped` or `stopped`. <!-- ref:pm:runs.job-state -->

### Budget

The limits are checked twice: for the whole forecast before the start, and in `claim` right before every job: <!-- ref:pm:costs.limit -->

```
costs of finished jobs + forecast of running jobs + forecast of this job ≤ limit per run
the same + costs earlier this month                                     ≤ limit per month
```

The second check is needed because a picture can cost more than forecast.

| | Source of the cost |
|---|---|
| OpenAI | Calculated from the reported tokens (`cost_exact: true`) <!-- ref:pm:costs.exact --> |
| Replicate | Price table: start values in `catalog`, changed values in the settings <!-- ref:pm:costs.estimated --> |

### Never pay twice

Every job has a key: a hash of the path, size and change date of the photo, the model, the mode, the model settings and the complete prompt. If the history has a finished job with the same key and its file still exists, the job is left out. A changed prompt or note gives a new key, and so a new picture. <!-- ref:pm:runs.job-key --> <!-- ref:pm:runs.never-pay-twice -->

In `provider.send`, only `429 too many requests` is repeated, because then nothing was started. All other errors end the job. Reading the status and downloading a finished picture may be repeated, because that is free.

### Progress

A provider reports no usable progress, so it is estimated from the time. The expected time of a model is the median of its last 9 successful runs and the start value from `catalog`. Queued jobs of the running order get the new value as soon as a job is done. The bar follows the time up to 85 %, then slows down and never reaches 100 % before the result is there.

## Files and names

Results lie next to the original, and the **file name is the link between them**. There is no database that could get out of step with the folder, and results of the earlier PowerShell scripts are found as well.

```
<photo>_<owner>_<model>_v<n>.jpg                        restored
<photo>_colorized_<owner>_<model>_c<n>.jpg              colorized
<any of these>_original-details.jpg                     original with AI colors
```

`<n>` is the next free number. If a restored version is colorized, its whole name comes first. `parseVersion` in `photos.go` reads the names, `resultBase` makes them.

`WriteNew` writes to a temporary file and renames it, so there are no half-written pictures.

The app data folder (`%APPDATA%\PicMend`) contains:

| File | Content |
|---|---|
| `config.json` | Settings, prices, own scenes, changed prompts, and the keys as readable text |
| `photos.json` | Paths of the photo list. `Restore` opens them at the start. A deleted photo is taken off, one in a missing folder stays hidden until the folder is back. Without this file, the list starts with the photos in the history |
| `history.jsonl` | One line per job: photo, model, prompt, time, cost, result file |
| `picks.json` | Best version of each photo <!-- ref:pm:photos.best-version --> |
| `screenshots\` | Pictures of the window, made by the button, F8 or `PicMend.exe --screenshot` |
| `rescued\` | Pictures that could not be saved next to the photo <!-- ref:pm:operation.rescued --> |

The history is only appended to. A last line that was cut off by a crash is ignored when reading. If `config.json`, `photos.json` or `picks.json` is damaged, PicMend does not start and does not overwrite it. The reason is written to `%APPDATA%\PicMend-error.txt`.

## Original details

Both methods are in `imaging/color.go`. They refuse to work if the proportions differ by more than 3 %, because then the AI has changed the framing. <!-- ref:pm:photos.original-details -->

**Restored photos (`RestoredColors`)**: learns *which color becomes which color*.

1. Reduce the scan and the AI result to 608 pixels width.
2. Group the pixels by color, 20 steps per channel. For each group with at least 4 pixels, take the average color in the scan and the median color in the AI result. The median ignores small things that the AI added or removed.
3. Fit a third-degree polynomial with 20 terms per channel by weighted least squares. The weight is the square root of the group size, so rare colors count too. A small regularization pulls towards "change nothing".
4. Apply it to every pixel of the full scan.

Only these 60 numbers come from the AI result. They contain no positions, so no object can be added or removed. The price: the same input color always gives the same output color, so a tint that differs across the photo is not corrected separately.

**Colorized photos (`ColorizedDetails`)**: a grey value does not tell the color, so positions are needed. The brightness comes from the scan, and only the slightly blurred color comes from the AI result. Where a color does not fit the brightness, the color is reduced. Shapes stay those of the scan, but the AI can still choose a wrong color for a place.

## Providers

`provider.Provider` has two methods: `Run` for one picture and `Check` for a free test of the key, used by the settings.

**Replicate:** read the model description and compare our settings with it → upload → start → ask for the status every 2 seconds → download → delete the upload. If a model has lost its image field or its prompt, or needs a new setting, the job ends before anything is paid. If an optional setting is no longer allowed, it is left out and noted on the job. The token is sent only to Replicate's own addresses.

**OpenAI:** one request to `/images/edits`, the picture comes back in the answer. `Size` finds the size of about 4 megapixels, in multiples of 16, that fits the shape of the photo best.

## Version and updates

`build.ps1` writes the version and the build date into the program. Go adds the commit itself. `BuildInfo` in `internal/app/update.go` reads them.

Only the release workflow also sets `updateURL` and `updateKey`, so only released versions look for updates: <!-- ref:pm:operation.update --> <!-- ref:pm:operation.update-key -->

1. The workflow signs `PicMend-windows-amd64.exe` and describes it in `manifest.json`. Both are files of the release.
2. PicMend reads the `manifest.json` of the newest release at the start, or when the user asks.
3. On the button, Wails downloads the file and checks its digest and signature with the built-in public key. A wrong file is deleted.
4. PicMend closes, a helper swaps the file and starts the new version. If that fails, the helper puts the old file back.

A run is never interrupted: `InstallUpdate` refuses during a run, and `Start` refuses during the restart. If a run was started during the download, the restart waits until the user asks again.

In the workflow, the job that builds with the npm packages cannot read the private key or write to the repository. A second job signs and publishes.

## Prompts

A prompt is built from the rules of the mode (add nothing, remove nothing, do not beautify), the text of the scene in place of `{kind}`, and the user's note. The user can change every built-in text. `config.json` keeps only texts that differ, so a reset gives exactly the old prompt and finds results that were already paid for. The scenes name **no objects** on purpose: an early prompt named objects, and a model added objects that were not in the photo. Own scenes replace only the scene text, never the rules. <!-- ref:pm:prompts.prompt --> <!-- ref:pm:prompts.rules --> <!-- ref:pm:prompts.scene --> <!-- ref:pm:prompts.note -->

## Interface

| File | Task |
|---|---|
| `App.svelte` | Loads the state, holds the selection, connects everything |
| `PhotoList.svelte` | Photos as tiles, selection for the run, menu to add and clear |
| `Stage.svelte` | Slider, side by side, all versions; zoom and pan |
| `Pane.svelte` | One picture at the shared zoom and position, with the frame around the chosen spot |
| `Strip.svelte` | Versions as tiles that all show the chosen spot, red ring around the best one |
| `Setup.svelte`, `Progress.svelte` | Order with forecast; running jobs |
| `Prompts.svelte` | Every prompt with edit and reset, own scenes |
| `BlindTest.svelte`, `blind.ts` | Rating without model names; random order and ranking. Answers are possible only when both pictures are loaded |
| `Notice.svelte`, `Link.svelte` | What is sent to the providers; links that open in the user's browser. `isProviderPage` in `api.go` allows only pages of Replicate and OpenAI |
| `About.svelte` | Version, commit, build date and updates |
| `Shortcuts.svelte` | Help with all keys, made from the table `shortcuts` in `App.svelte`, which also runs them |
| `SettingsDialog.svelte` | Keys, budget, prices |
| `lib/api.ts`, `lib/types.ts` | Requests, and the types of the Go structs, kept in step by hand |

Zoom and position are fractions of the photo, not pixels. All versions are laid exactly over the original, even if a model returned another size.

`Pane` and `Stage` must both use `fitWidth` from `lib/format.ts`, otherwise clicks hit the wrong spot. `crop` in the same file places the photo in the tiles and the frame in the photo, so both always show the same part.

The window is one light surface without panels, so that the photo gets the room. It is neutral, because colored or black surroundings change how skin tones are judged. Light surroundings make a photo look darker, so the menu can switch to middle grey (`:root.grey` in `app.css`). Red is used only for the best version.

Full screen uses the browser's own `requestFullscreen`. Wails then makes the window as large as the screen, so there is no Go code for it, and it also works in `picmend-dev`. The browser handles Esc itself.

## Concurrency

- `App.mu` protects the list of photos, the run and its jobs. It is never held during file or network access.
- `Store.mu` protects settings, history and picks. `App` may call `Store` while holding `App.mu`, never the other way round.
- `findVersions` returns a new list instead of changing the old one, so a copied state stays valid.

## Security

- Keys are stored as readable text. This is a deliberate decision: limits at the provider are the protection. The interface only learns *whether* a key is saved.
- Uploads contain no metadata and always have the name `photo.jpg`.
- `picmend-dev` does open a port, but only on `127.0.0.1`. It refuses other host names and requests from other web pages.

- Updates are installed only with a valid signature. Without the public key in the program there are no updates at all.

## Tests

`go test ./internal/...` needs no keys and costs nothing. The providers run against local test servers.

| Area | What is tested |
|---|---|
| `imaging` | A tint is removed, invented objects do not get in, brightness stays, all EXIF orientations, damaged headers, no overwriting |
| `provider` | Settings, retry only after 429, refusal is not repeated, cancel and cleanup, changed models, no key in error texts |
| `app` | File names, never pay twice (also after a restart), budget with too low a forecast, stop, rejected key, no keys in the state, no update during a run |

`npm run check` checks the types of the interface. Not tested automatically: `main.go`, `update.go`, the interface itself and the real providers.

## How to extend

**A new Replicate model:** add an entry to `Models()` in `catalog/models.go`. `ImageKey`, `ImageList` and `Input` must match the API page of the model. Set `Community` for models that need a version ID, `NoColorFix` if the model does not correct colors, and `FixedShapes` if it knows only certain proportions. Do not change the `ID` later, because file names depend on it.

**A new scene:** add it to `Scenes()` in `catalog/prompts.go`, or in the prompts dialog without any code.

**A new provider:** implement `provider.Provider`, add it to `realProvider` and `models` in `app.go`, and add its key to `Config`, the settings and the check in `prepare`.

## Decisions

| Decision | Instead of | Reason |
|---|---|---|
| HTTP requests inside the window | Generated Wails bindings | The same interface runs in a browser with simulated providers |
| Asking for the state regularly | Events from Go | Simple, and the interface cannot miss anything |
| File names as the link | Database | The folder stays usable without PicMend |
| JSON files | SQLite | Small amounts of data, readable, no extra dependency |
| Own image code | Image library | About 600 lines, and no dependency apart from Wails |
| Keys as readable text | Windows Credential Manager | Simple; hard limits at the provider protect against damage |
| No automatic face correction | Face detection | Decided against; clicking a spot compares the faces instead |

## Known limits

- The cost of Replicate jobs is an estimate from the price table. Failed and stopped Replicate jobs count as $0, although they may have been charged.
- A model without a price is not covered by the limits. The forecast warns about it.
- A picture in `rescued\` does not count as finished. The same order would pay for it again.
- The current run is only in memory. After a restart, unfinished pictures have to be started again.
- Folders are not searched recursively. Only JPEG and PNG are supported.
- Two photos with the same name but different endings, such as `a.jpg` and `a.png`, share their versions.
- The metadata of results does not contain the model and prompt yet. They are in `history.jsonl`.

<!-- Generated, do not edit. Change the comments in the source files, then run: go generate ./... -->
# Glossary

The terms of this project. Each one is defined in a comment in the file on the right, and its key starts with `pm:`.

## Photos and versions

The pictures that PicMend shows and compares.

| Key | Meaning | Defined in |
|---|---|---|
| <a id="photos.ai-result"></a>`pm:photos.ai-result` | A [`pm:photos.version`](#photos.version) as the model drew it. The model draws the whole picture again, so it can add, remove or change things. The opposite is [`pm:photos.original-details`](#photos.original-details). | [internal/app/photos.go](<../internal/app/photos.go>) |
| <a id="photos.best-version"></a>`pm:photos.best-version` | The one [`pm:photos.version`](#photos.version) of a photo that the user marked as best, directly or with the blind test. The code calls it picked version or pick. | [internal/app/app.go](<../internal/app/app.go>) |
| <a id="photos.original"></a>`pm:photos.original` | The photo file that the user added, usually a scan. PicMend never changes it. The interface calls it original scan. In the code, `Photo` is the original together with its versions. | [internal/app/photos.go](<../internal/app/photos.go>) |
| <a id="photos.original-details"></a>`pm:photos.original-details` | A free [`pm:photos.version`](#photos.version), calculated on this computer: the [`pm:runs.source`](#runs.source) with only the colors of an [`pm:photos.ai-result`](#photos.ai-result), so nothing is added or removed, but dust and scratches stay. Not possible if the AI changed the proportions by more than 3 %, or for restored photos if the model does not correct colors. Not the same as [`pm:photos.original`](#photos.original). The code also calls it details. | [internal/app/photos.go](<../internal/app/photos.go>) |
| <a id="photos.version"></a>`pm:photos.version` | A picture that a run or [`pm:photos.original-details`](#photos.original-details) made from a photo, either restored or colorized. It belongs to the [`pm:photos.original`](#photos.original) by its file name. Not the same as [`pm:operation.app-version`](#operation.app-version). | [internal/app/photos.go](<../internal/app/photos.go>) |

## Runs

What happens between the order and the finished pictures.

| Key | Meaning | Defined in |
|---|---|---|
| <a id="runs.job"></a>`pm:runs.job` | One photo with one model, the smallest part of a [`pm:runs.run`](#runs.run). It makes one [`pm:photos.ai-result`](#photos.ai-result) and, if the user wants it and it is possible, its [`pm:photos.original-details`](#photos.original-details). | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="runs.job-key"></a>`pm:runs.job-key` | Hash of path, size and change date of the [`pm:runs.source`](#runs.source), the model and its settings, the [`pm:prompts.mode`](#prompts.mode) and the [`pm:prompts.prompt`](#prompts.prompt). It makes [`pm:runs.never-pay-twice`](#runs.never-pay-twice) possible. The history calls it `key`. Not the same as [`pm:operation.api-key`](#operation.api-key). | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="runs.job-state"></a>`pm:runs.job-state` | Where a [`pm:runs.job`](#runs.job) is: `queued`, `running`, then `done`, `failed` or `stopped`. A job that never starts goes from `queued` to `stopped`, or to `skipped` if an earlier job found that the provider rejects the [`pm:operation.api-key`](#operation.api-key) or has no credit left, or if a [`pm:costs.limit`](#costs.limit) would be passed. Results left out by [`pm:runs.never-pay-twice`](#runs.never-pay-twice) are not skipped jobs, although `Plan.Skipped` counts them. | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="runs.never-pay-twice"></a>`pm:runs.never-pay-twice` | A [`pm:runs.order`](#runs.order) makes no [`pm:runs.job`](#runs.job) for a result that the history already has with the same [`pm:runs.job-key`](#runs.job-key), as long as the file exists and the user does not ask for it again. During a run, a request that may already have cost money is not repeated either. | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="runs.order"></a>`pm:runs.order` | What the user wants: photos × models, with [`pm:prompts.mode`](#prompts.mode), [`pm:prompts.scene`](#prompts.scene), [`pm:prompts.note`](#prompts.note) and options. It becomes the jobs of a [`pm:runs.run`](#runs.run). | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="runs.run"></a>`pm:runs.run` | One started [`pm:runs.order`](#runs.order). It works on several jobs at once, three if the user has not changed it. Only one run can be active. `Provider.Run` and a few comments mean a single [`pm:runs.job`](#runs.job) instead. | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="runs.source"></a>`pm:runs.source` | The picture that a [`pm:runs.job`](#runs.job) works on: the [`pm:photos.original`](#photos.original) or, for colorizing if the user wants it, the [`pm:photos.best-version`](#photos.best-version) if that is a restored one. | [internal/app/run.go](<../internal/app/run.go>) |

## Prompts

The texts that the AI gets.

| Key | Meaning | Defined in |
|---|---|---|
| <a id="prompts.mode"></a>`pm:prompts.mode` | What the model is asked to do: restore or colorize. Not every model can do both. | [internal/catalog/models.go](<../internal/catalog/models.go>) |
| <a id="prompts.note"></a>`pm:prompts.note` | What the user writes about the photos of one [`pm:runs.order`](#runs.order), such as known colors. It comes at the end of the [`pm:prompts.prompt`](#prompts.prompt). Not the same as `Notes` of a job, which are messages from PicMend. | [internal/catalog/prompts.go](<../internal/catalog/prompts.go>) |
| <a id="prompts.prompt"></a>`pm:prompts.prompt` | The complete text that a model gets: [`pm:prompts.rules`](#prompts.rules) with [`pm:prompts.scene`](#prompts.scene) and [`pm:prompts.note`](#prompts.note). Some models take no prompt. | [internal/catalog/prompts.go](<../internal/catalog/prompts.go>) |
| <a id="prompts.rules"></a>`pm:prompts.rules` | The text around the [`pm:prompts.scene`](#prompts.scene), one per [`pm:prompts.mode`](#prompts.mode): what the model may do, and that it must add and remove nothing. The scene goes in place of `{kind}`. The user can change the rules. The constant `rules` is only the part that both modes share. | [internal/catalog/prompts.go](<../internal/catalog/prompts.go>) |
| <a id="prompts.scene"></a>`pm:prompts.scene` | A kind of photo, such as "Faded, purple tint", and the text about it in the [`pm:prompts.prompt`](#prompts.prompt). The user can add own ones. The built-in [`pm:prompts.rules`](#prompts.rules) for colorizing do not use it. The interface calls it kind of photo. The code also uses the type `Scene` for the rules. | [internal/catalog/prompts.go](<../internal/catalog/prompts.go>) |

## Costs

What a run costs, before and after, and what stops it from costing too much.

| Key | Meaning | Defined in |
|---|---|---|
| <a id="costs.estimated"></a>`pm:costs.estimated` | A cost from the price table, because the provider reports none, as with Replicate. The settings can change these prices. Without a picture it counts as $0, even if the provider charged something. Not the same as [`pm:costs.forecast`](#costs.forecast). | [internal/store/store.go](<../internal/store/store.go>) |
| <a id="costs.exact"></a>`pm:costs.exact` | A cost calculated from the tokens that the provider reported, with the token prices built into PicMend. Only OpenAI reports them. | [internal/store/store.go](<../internal/store/store.go>) |
| <a id="costs.forecast"></a>`pm:costs.forecast` | Number of pictures, cost and time of an [`pm:runs.order`](#runs.order) before it starts, with warnings and the reason if it cannot start. The code calls it plan. Not the same as [`pm:costs.estimated`](#costs.estimated), which is known afterwards. | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="costs.limit"></a>`pm:costs.limit` | An amount, one per [`pm:runs.run`](#runs.run) and one per month. PicMend starts nothing that would pass it, but a picture that costs more than expected can still go over it. Checked with the [`pm:costs.forecast`](#costs.forecast) before the start and again before every [`pm:runs.job`](#runs.job). The settings and some messages say budget. Not the limit or the credit at the provider, which protects the key itself. | [internal/app/run.go](<../internal/app/run.go>) |

## Operation

Keys, files of the program and updates.

| Key | Meaning | Defined in |
|---|---|---|
| <a id="operation.api-key"></a>`pm:operation.api-key` | The secret that lets PicMend use an account at OpenAI or Replicate, which calls it token. Stored as readable text. Not the same as [`pm:runs.job-key`](#runs.job-key) or [`pm:operation.update-key`](#operation.update-key). | [internal/store/store.go](<../internal/store/store.go>) |
| <a id="operation.app-data"></a>`pm:operation.app-data` | The folder `%APPDATA%\PicMend` with settings, keys, photo list, history, best versions, screenshots and [`pm:operation.rescued`](#operation.rescued) pictures. All other results are next to their originals. | [internal/store/store.go](<../internal/store/store.go>) |
| <a id="operation.app-version"></a>`pm:operation.app-version` | The version of PicMend itself, such as 1.2.3, shown with commit and build date. Not the same as [`pm:photos.version`](#photos.version). | [internal/app/update.go](<../internal/app/update.go>) |
| <a id="operation.rescued"></a>`pm:operation.rescued` | A paid [`pm:photos.ai-result`](#photos.ai-result) that could not be saved next to its [`pm:runs.source`](#runs.source), so it is in the folder `rescued` of the [`pm:operation.app-data`](#operation.app-data). Its cost counts, but its [`pm:runs.job`](#runs.job) has failed, so the same order would pay again. | [internal/app/run.go](<../internal/app/run.go>) |
| <a id="operation.update"></a>`pm:operation.update` | A newer [`pm:operation.app-version`](#operation.app-version) from the newest GitHub release. Only released versions look for it, and it is installed only when the user wants it, never during a [`pm:runs.run`](#runs.run). | [internal/app/update.go](<../internal/app/update.go>) |
| <a id="operation.update-key"></a>`pm:operation.update-key` | The public key inside a released PicMend. It accepts a [`pm:operation.update`](#operation.update) only if the file was signed with the private key, which is a secret of the GitHub repository. Not the same as [`pm:operation.api-key`](#operation.api-key). | [update.go](<../update.go>) |

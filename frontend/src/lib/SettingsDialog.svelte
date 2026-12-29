<script lang="ts">
  import { untrack } from 'svelte'
  import * as api from './api'
  import type { AppState, Scene } from './types'

  interface Props { app: AppState; onclose: () => void }
  let { app, onclose }: Props = $props()

  // The form starts with the saved values and is not changed by later updates.
  const start = untrack(() => app)
  const providers = [
    { id: 'replicate', name: 'Replicate', what: 'token', start: 'r8_…', field: 'replicateKey', saved: 'hasReplicateKey' },
    { id: 'openai', name: 'OpenAI', what: 'key', start: 'sk-…', field: 'openAiKey', saved: 'hasOpenAiKey' },
  ] as const
  type Provider = (typeof providers)[number]
  type Result = { state: 'busy' | 'good' | 'bad'; text: string }
  let keys = $state({ replicate: '', openai: '' })
  let tests = $state<Record<Provider['id'], Result | null>>({ replicate: null, openai: null })
  let runLimit = $state(start.settings.runLimitUsd)
  let monthLimit = $state(start.settings.monthLimitUsd)
  let parallel = $state(start.settings.parallel)
  let prices = $state(Object.fromEntries(start.models.map((m) => [m.id, m.priceUsd])))
  let scenes = $state<Scene[]>(start.scenes.filter((s) => s.custom).map((s) => ({ ...s })))
  let problem = $state('')

  const open = (el: HTMLDialogElement) => { el.showModal() }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    problem = ''
    try {
      await api.settings({
        ...(keys.replicate.trim() ? { replicateKey: keys.replicate } : {}),
        ...(keys.openai.trim() ? { openAiKey: keys.openai } : {}),
        runLimitUsd: Number(runLimit), monthLimitUsd: Number(monthLimit), parallel: Math.round(Number(parallel)),
        prices: Object.fromEntries(start.models.filter((m) => Number(prices[m.id]) !== m.priceUsd).map((m) => [m.id, Number(prices[m.id])])),
        scenes: $state.snapshot(scenes),
      })
      onclose()
    } catch (err) { problem = (err as Error).message }
  }
  async function test(p: Provider) {
    const key = keys[p.id].trim()
    tests[p.id] = { state: 'busy', text: `Asking ${p.name}…` }
    let result: Result
    try {
      await api.checkKey(p.id, key)
      result = { state: 'good', text: `${p.name} accepts ${key ? 'this' : 'the saved'} ${p.what}. The test does not check your credit.` }
    } catch (err) { result = { state: 'bad', text: (err as Error).message } }
    // The answer is only for the key that was tested.
    if (keys[p.id].trim() === key) tests[p.id] = result
  }
  async function removeKey(p: Provider) {
    tests[p.id] = null
    try { await api.settings({ [p.field]: '' }) } catch (err) { problem = (err as Error).message }
  }
</script>

<dialog {@attach open} {onclose} aria-labelledby="settings-title">
  <form onsubmit={save}>
    <h2 id="settings-title">Settings</h2>
    <div class="body">
      <section>
        <h3>Keys</h3>
        <p class="small">The keys are saved as readable text in <span class="path">{app.settings.folder}\config.json</span>. Anyone who can use your Windows account can read them. Use separate keys for PicMend and set a hard limit for them at OpenAI, and prepaid credit without auto reload at Replicate.</p>
        {#each providers as p (p.id)}
          <div class="field">
            <label for="key-{p.id}">{p.name} {p.what}</label>
            <div class="key">
              <input id="key-{p.id}" type="password" autocomplete="off" bind:value={keys[p.id]} oninput={() => (tests[p.id] = null)} placeholder={app.settings[p.saved] ? 'Saved. Enter a new one to replace it' : p.start} />
              <button type="button" class="line" disabled={tests[p.id]?.state === 'busy' || (!app.settings[p.saved] && !keys[p.id].trim())} onclick={() => test(p)}>Test</button>
            </div>
            <p class={['small', 'result', tests[p.id]?.state]} role="status">{tests[p.id]?.text ?? ''}</p>
          </div>
          {#if app.settings[p.saved]}<button type="button" class="plain small" onclick={() => removeKey(p)}>Remove the saved {p.what}</button>{/if}
        {/each}
      </section>
      <section>
        <h3>Budget</h3>
        <div class="three">
          <label class="field"><span>Per run, in $</span><input type="number" min="0" step="0.1" bind:value={runLimit} /></label>
          <label class="field"><span>Per month, in $</span><input type="number" min="0" step="1" bind:value={monthLimit} /></label>
          <label class="field"><span>Pictures at once</span><input type="number" min="1" max="8" step="1" bind:value={parallel} /></label>
        </div>
        <p class="small quiet">PicMend starts no picture that would pass a limit. It only knows its own runs.</p>
      </section>
      <section>
        <h3>Prices per picture, in $</h3>
        <p class="small quiet">Used for the forecast. Replicate shows the current price on each model page. For OpenAI, PicMend uses the real cost after each picture. 0 means unknown.</p>
        <div class="prices">
          {#each start.models as m (m.id)}<label><span>{m.label}</span><input type="number" min="0" step="any" bind:value={prices[m.id]} /></label>{/each}
        </div>
      </section>
      <section>
        <h3>Your own kinds of photos</h3>
        <p class="small quiet">The text says what should change. The rules to add nothing and remove nothing are always included.</p>
        {#each scenes as s, i (i)}
          <div class="scene">
            <input type="text" aria-label="Name" placeholder="Name" bind:value={s.label} />
            <textarea rows="3" aria-label="Text" placeholder="Remove the green tint…" bind:value={s.text}></textarea>
            <button type="button" class="plain small" onclick={() => scenes.splice(i, 1)}>Remove</button>
          </div>
        {/each}
        <button type="button" class="line" onclick={() => scenes.push({ id: '', label: '', hint: '', text: '', custom: true })}>Add a kind of photo</button>
      </section>
    </div>
    <div class="foot">
      {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
      <button type="button" class="line" onclick={onclose}>Cancel</button>
      <button class="main">Save settings</button>
    </div>
  </form>
</dialog>

<style>
  dialog { border: 0; border-radius: 16px; padding: 0; width: min(640px, 92vw); max-height: 88vh; background: var(--panel); color: var(--ink); box-shadow: 0 20px 60px rgb(0 0 0 / .45); }
  dialog::backdrop { background: rgb(60 60 60 / .6); }
  form { display: flex; flex-direction: column; max-height: 88vh; }
  h2 { padding: 22px 26px 12px; font-size: 26px; letter-spacing: -.02em; }
  .body { overflow-y: auto; padding: 0 26px 20px; display: grid; gap: 24px; }
  section { display: grid; gap: 9px; justify-items: start; }
  .field, .prices, .three, .scene { width: 100%; }
  .field { display: grid; gap: 4px; }
  .key { display: flex; gap: 8px; }
  .key input { flex: 1; min-width: 0; }
  .result:empty { display: none; }
  .good::before { content: '✓ '; }
  .bad { font-weight: 600; }
  .path { user-select: text; font-weight: 500; }
  .three { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
  .prices { display: grid; grid-template-columns: 1fr 1fr; gap: 6px 24px; }
  .prices label { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
  .prices input { width: 84px; }
  .scene { display: grid; gap: 6px; justify-items: start; padding-bottom: 10px; border-bottom: 1px solid var(--line); }
  .foot { display: flex; justify-content: flex-end; align-items: center; gap: 10px; padding: 14px 26px; border-top: 1px solid var(--line); }
  .foot button { min-height: 42px; font-size: 15px; }
  .problem { margin-right: auto; font-weight: 600; }
</style>

<script lang="ts">
  import * as api from './api'
  import { duration, plural, usd } from './format'
  import type { AppState, Mode, Order, Plan } from './types'

  interface Props {
    app: AppState
    selected: Set<string>
    onerror: (text: string) => void
  }
  let { app, selected, onerror }: Props = $props()

  let mode = $state<Mode>('restore')
  let sceneId = $state('purple')
  let note = $state('')
  let details = $state(true)
  let usePicked = $state(true)
  let again = $state(false)
  let chosen = $state<Record<Mode, string[]> | null>(null)
  let plan = $state.raw<Plan | null>(null)
  let starting = $state(false)

  const able = (m: Mode) => app.models.filter((x) => (m === 'restore' ? x.restores : x.colorizes))
  const models = $derived(able(mode))
  const picks = $derived(chosen?.[mode] ?? models.filter((m) => m.default).map((m) => m.id))
  const scene = $derived(app.scenes.find((s) => s.id === sceneId) ?? app.scenes[0])
  const order = $derived<Order>({
    photoIds: app.photos.filter((p) => selected.has(p.id)).map((p) => p.id),
    modelIds: picks, mode, sceneId: scene.id, note, details, usePicked, again,
  })
  // Anything that can change the forecast.
  const signature = $derived(JSON.stringify([order, app.settings, app.spentUsd, app.models.map((m) => [m.priceUsd, m.seconds]), app.photos.map((p) => [p.id, p.pickedId, p.versions?.length])]))

  function toggle(id: string) {
    const base = chosen ?? { restore: able('restore').filter((m) => m.default).map((m) => m.id), colorize: able('colorize').filter((m) => m.default).map((m) => m.id) }
    chosen = { ...base, [mode]: picks.includes(id) ? picks.filter((x) => x !== id) : [...picks, id] }
  }

  $effect(() => {
    void signature
    const o = order
    let current = true
    const timer = setTimeout(async () => {
      try {
        const p = await api.plan(o)
        if (current) plan = p
      } catch (e) {
        if (current) onerror((e as Error).message)
      }
    }, 120)
    return () => { current = false; clearTimeout(timer) }
  })

  async function start() {
    starting = true
    try { await api.run(order) } catch (e) { onerror((e as Error).message) }
    starting = false
  }
</script>

<div class="setup">
  <div class="modes" role="group" aria-label="What to do">
    <button aria-pressed={mode === 'restore'} onclick={() => (mode = 'restore')}>Restore</button>
    <button aria-pressed={mode === 'colorize'} onclick={() => (mode = 'colorize')}>Colorize</button>
  </div>

  {#if mode === 'restore'}
    <div class="field" role="group" aria-labelledby="kind"><span id="kind">What kind of photo is it?</span>
      <div class="kinds">
        {#each app.scenes as s (s.id)}<button class="line" aria-pressed={s.id === scene.id} onclick={() => (sceneId = s.id)}>{s.label}</button>{/each}
      </div>
      {#if scene.hint}<span class="quiet small">{scene.hint}</span>{/if}
    </div>
  {:else}
    <label class="check"><input type="checkbox" bind:checked={usePicked} /><span>Start from the picked restored version, if there is one</span></label>
  {/if}

  <label class="field"><span>{mode === 'restore' ? 'Anything the AI should know?' : 'Colors you know'}</span>
    <textarea rows="2" bind:value={note} placeholder={mode === 'restore' ? 'The white spot on the jacket is a button, keep it.' : 'The car was light blue.'}></textarea>
    <span class="quiet small">Name only things that are really there. Models tend to add what they read.</span>
  </label>

  <fieldset>
    <legend>Models</legend>
    {#each models as m (m.id)}
      <label class="model" title={m.id}>
        <input type="checkbox" checked={picks.includes(m.id)} onchange={() => toggle(m.id)} />
        <span class="who"><span class="label">{m.label}</span><span class="quiet small">{m.hint}</span></span>
        <span class="num">{m.priceUsd ? usd(m.priceUsd) : 'no price'}<br /><span class="quiet">{duration(m.seconds)}</span></span>
      </label>
    {/each}
  </fieldset>

  <label class="check"><input type="checkbox" bind:checked={details} />
    <span>Also make original details<br /><span class="quiet small">Your scan with only the colors of the AI. Free, nothing can be added or removed.</span></span></label>

  <details>
    <summary>Show the prompt</summary>
    <p class="prompt small">{plan?.prompt ?? ''}</p>
  </details>

  <div class="forecast" aria-live="polite">
    {#if plan}
      {#each plan.warnings ?? [] as w (w)}<p class="warn small">{w}</p>{/each}
      {#if plan.skipped}
        <label class="check small"><input type="checkbox" bind:checked={again} /><span>{plural(plan.skipped, 'result')} from the same prompt already exist and will not be paid again. Make {plan.skipped === 1 ? 'it' : 'them'} again anyway</span></label>
      {:else if again}
        <label class="check small"><input type="checkbox" bind:checked={again} /><span>Make existing results again</span></label>
      {/if}
      {#if plan.blocked}<p class="blocked">{plan.blocked}</p>
      {:else}<p class="sum"><span class="price"><span class="sr">About </span>{usd(plan.costUsd)}</span> <span class="quiet">{plural(plan.jobs, 'picture')} from {plural(order.photoIds.length, 'photo')},<br />about {duration(plan.seconds)}</span></p>{/if}
      <button class="main" disabled={!!plan.blocked || starting} onclick={start}>
        {mode === 'restore' ? 'Restore' : 'Colorize'}{order.photoIds.length ? ` ${plural(order.photoIds.length, 'photo')}` : ''}
      </button>
    {/if}
  </div>
</div>

<style>
  .setup { display: flex; flex-direction: column; gap: 18px; padding: 14px 22px 0; min-height: 100%; }
  .modes { display: flex; gap: 18px; }
  .modes button { padding: 0; border-radius: 4px; background: none; font-size: 26px; font-weight: 700; letter-spacing: -.02em; color: #6b6b6b; }
  .modes button:hover, .modes button[aria-pressed='true'] { background: none; color: var(--ink); }
  .kinds { display: flex; flex-wrap: wrap; gap: 6px; padding: 3px 0; }
  .kinds button { min-height: 32px; padding: 2px 12px; font-size: 14px; font-weight: 500; }
  .kinds button[aria-pressed='true'], .kinds button[aria-pressed='true']:hover { background: var(--ink); border-color: var(--ink); color: #fff; }
  .field { display: grid; gap: 5px; }
  .field > span:first-child, legend { font-weight: 600; }
  fieldset { border: 0; padding: 0; margin: 0; }
  legend { padding: 0; margin-bottom: 6px; }
  .model { display: flex; gap: 11px; padding: 8px 0; align-items: center; border-top: 1px solid var(--line); cursor: pointer; }
  .who { display: grid; flex: 1; line-height: 1.3; }
  .label { font-weight: 600; }
  .model .num { text-align: right; line-height: 1.3; white-space: nowrap; }
  .model .num .quiet { font-weight: 400; }
  .check { display: flex; gap: 11px; line-height: 1.35; cursor: pointer; }
  summary { cursor: pointer; }
  .prompt { white-space: pre-wrap; user-select: text; background: var(--sheet); border-radius: 8px; padding: 10px 12px; margin-top: 6px; max-height: 240px; overflow-y: auto; }
  .forecast { position: sticky; bottom: 0; margin: auto -22px 0; padding: 14px 22px 18px; background: var(--panel); display: grid; grid-template-columns: minmax(0, 1fr); overflow-wrap: anywhere; gap: 10px; border-top: 1px solid var(--line); }
  .warn { padding: 8px 11px; border-radius: 8px; background: #e4e4e4; }
  .blocked { font-weight: 600; }
  .sum { display: flex; align-items: center; gap: 12px; line-height: 1.3; }
  .price { font-size: 38px; font-weight: 700; line-height: 1; letter-spacing: -.03em; }
</style>

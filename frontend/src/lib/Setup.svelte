<script lang="ts">
  import * as api from './api'
  import { duration, plural, usd } from './format'
  import type { AppState, Mode, Order, Plan } from './types'

  interface Props {
    app: AppState
    selected: Set<string>
    onerror: (text: string) => void
    onnotice: () => void
    onprompts: (p: { mode: Mode; sceneId: string; note: string }) => void
  }
  let { app, selected, onerror, onnotice, onprompts }: Props = $props()

  let mode = $state<Mode>('restore')
  let sceneId = $state('general')
  let note = $state('')
  let details = $state(true)
  let usePicked = $state(true)
  let again = $state(false)
  let chosen = $state<Record<Mode, string[]> | null>(null)
  let plan = $state.raw<Plan | null>(null)
  let starting = $state(false)

  const able = (m: Mode) => app.models.filter((x) => (m === 'restore' ? x.restores : x.colorizes))
  const models = $derived(able(mode))
  const receivers = $derived([...new Set(models.filter((m) => picks.includes(m.id)).map((m) => (m.provider === 'openai' ? 'OpenAI' : 'Replicate')))].join(' and '))
  const picks = $derived(chosen?.[mode] ?? models.filter((m) => m.default).map((m) => m.id))
  const scene = $derived(app.scenes.find((s) => s.id === sceneId) ?? app.scenes[0])
  /** What the prompts dialog needs to show the prompt of this run. */
  export const current = () => ({ mode, sceneId: scene.id, note })
  const order = $derived<Order>({
    photoIds: app.photos.filter((p) => selected.has(p.id)).map((p) => p.id),
    modelIds: picks, mode, sceneId: scene.id, note, details, usePicked, again,
  })
  // Anything that can change the forecast.
  const signature = $derived(JSON.stringify([order, app.settings, app.rules, app.scenes, app.spentUsd, app.models.map((m) => [m.priceUsd, m.seconds]), app.photos.map((p) => [p.id, p.pickedId, p.versions?.length])]))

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

{#snippet promptButton()}<button class="plain see" onclick={() => onprompts(current())}>See and edit the prompts</button>{/snippet}

<div class="setup">
  <div class="tabs modes" role="group" aria-label="What to do">
    <button aria-pressed={mode === 'restore'} onclick={() => (mode = 'restore')}>Restore</button>
    <button aria-pressed={mode === 'colorize'} onclick={() => (mode = 'colorize')}>Colorize</button>
  </div>

  {#if mode === 'restore'}
    <label class="field"><span>Kind of photo</span>
      <select value={scene.id} onchange={(e) => (sceneId = e.currentTarget.value)}>
        {#each app.scenes as s (s.id)}<option value={s.id}>{s.label}</option>{/each}
      </select>
      {#if scene.hint}<span class="quiet small">{scene.hint}</span>{/if}
    </label>
    {@render promptButton()}
  {:else}
    <label class="check"><input type="checkbox" bind:checked={usePicked} /><span>Start from the picked restored version, if there is one</span></label>
    {@render promptButton()}
  {/if}

  <label class="field"><span>{mode === 'restore' ? 'Anything the AI should know?' : 'Colors you know'}</span>
    <textarea rows="2" bind:value={note} placeholder={mode === 'restore' ? 'The white spot on the jacket is a button, keep it.' : 'The car was light blue.'}></textarea>
    <span class="quiet small">Name only things that are really there. Models tend to add what they read.</span>
  </label>

  <fieldset>
    <legend>Models</legend>
    {#each models as m (m.id)}
      <label class="model" title="{m.hint}. About {duration(m.seconds)}">
        <input type="checkbox" checked={picks.includes(m.id)} onchange={() => toggle(m.id)} />
        <span class="who">{m.label}</span>
        <span class="num quiet">{m.priceUsd ? usd(m.priceUsd) : 'no price'}</span>
      </label>
    {/each}
  </fieldset>

  <label class="check"><input type="checkbox" bind:checked={details} />
    <span>Also make original details<br /><span class="quiet small">Your scan with only the colors of the AI. Free, nothing can be added or removed.</span></span></label>

  {#if plan?.warnings?.length}
    <div class="field" role="status">{#each plan.warnings as w (w)}<p class="warn small">{w}</p>{/each}</div>
  {/if}
  <div class="forecast" aria-live="polite">
    {#if plan}
      {#if plan.skipped}
        <label class="check small"><input type="checkbox" bind:checked={again} /><span>{plural(plan.skipped, 'result')} from the same prompt already exist and will not be paid again. Make {plan.skipped === 1 ? 'it' : 'them'} again anyway</span></label>
      {:else if again}
        <label class="check small"><input type="checkbox" bind:checked={again} /><span>Make existing results again</span></label>
      {/if}
      {#if plan.blocked}<p class="blocked">{plan.blocked}</p>
      {:else}<p>{plural(plan.jobs, 'picture')} from {plural(order.photoIds.length, 'photo')}, about {duration(plan.seconds)}</p>
        <p class="small">This sends your photos to {receivers}. Only send what you trust them with. <button class="plain small" onclick={onnotice}>Read more</button></p>{/if}
      <button class="main" disabled={!!plan.blocked || starting} onclick={start}>
        {mode === 'restore' ? 'Restore' : 'Colorize'}{!plan.blocked && plan.costUsd ? ` for about ${usd(plan.costUsd)}` : ''}
      </button>
    {/if}
    <p class="small quiet">{usd(app.spentUsd)} of {usd(app.settings.monthLimitUsd)} used this month</p>
  </div>
</div>

<style>
  .setup { display: flex; flex-direction: column; gap: 20px; padding: 18px 24px 0 8px; min-height: 100%; }
  .modes button { font-size: 20px; font-weight: 700; letter-spacing: -.02em; }
  select, textarea { border-color: transparent; }
  select { min-height: 42px; }
  .field { display: grid; gap: 5px; }
  .field > span:first-child, legend { font-weight: 600; }
  fieldset { border: 0; padding: 0; margin: 0; }
  legend { padding: 0; margin-bottom: 4px; }
  .model { display: flex; gap: 11px; min-height: 38px; align-items: center; cursor: pointer; }
  .who { flex: 1; }
  .check { display: flex; gap: 11px; line-height: 1.35; cursor: pointer; }
  .see { justify-self: start; align-self: flex-start; margin-top: -12px; }
  .forecast { position: sticky; bottom: 0; margin-top: auto; padding: 12px 0 18px; background: var(--ground); display: grid; grid-template-columns: minmax(0, 1fr); overflow-wrap: anywhere; gap: 10px; }
  .warn { padding: 9px 12px; border-radius: 10px; background: rgb(255 255 255 / .6); }
  .blocked { font-weight: 600; }
</style>

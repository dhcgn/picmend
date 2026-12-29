<script lang="ts">
  import { onMount } from 'svelte'
  import * as api from './lib/api'
  import { duration, usd } from './lib/format'
  import Loupe from './lib/Loupe.svelte'
  import PhotoList from './lib/PhotoList.svelte'
  import Progress from './lib/Progress.svelte'
  import SettingsDialog from './lib/SettingsDialog.svelte'
  import Setup from './lib/Setup.svelte'
  import Stage, { type Compare } from './lib/Stage.svelte'
  import Strip from './lib/Strip.svelte'
  import type { AppState, Version, View } from './lib/types'

  let app = $state.raw<AppState | null>(null)
  let currentId = $state('')
  let selected = $state.raw(new Set<string>())
  let versionId = $state('')
  let leftId = $state('')
  let detailed = $state(false)
  let compare = $state<Compare>('slider')
  let view = $state.raw<View>({ zoom: 1, x: 0.5, y: 0.5 })
  let spot = $state.raw<{ x: number; y: number } | null>(null)
  let settingsOpen = $state(false)
  let hideRun = $state(false)
  let message = $state('')
  let stage = $state<Stage>()

  const photo = $derived(app?.photos.find((p) => p.id === currentId) ?? app?.photos[0] ?? null)
  const versions = $derived(photo?.versions ?? [])
  const items = $derived(versions.filter((v) => !v.details).map((version) => {
    const base = version.name.replace(/\.[^.]+$/, '')
    return { version, pair: versions.find((v) => v.details && v.name.startsWith(`${base}_original-details.`)) ?? null }
  }))
  const item = $derived(items.find((i) => i.version.id === versionId) ?? items[0] ?? null)
  const right = $derived(item ? (detailed && item.pair ? item.pair : item.version) : null)
  const left = $derived(leftId && leftId !== right?.id ? (versions.find((v) => v.id === leftId) ?? null) : null)
  const shown = $derived(items.map((i) => (detailed && i.pair ? i.pair : i.version)))
  const showRun = $derived(!!app?.run && (app.run.active || !hideRun))

  let lastText = ''
  let lastNotice = 0
  let seen = new Set<string>()
  let messageTimer: ReturnType<typeof setTimeout> | undefined

  function say(text: string) {
    message = text
    clearTimeout(messageTimer)
    messageTimer = setTimeout(() => (message = ''), 9000)
  }

  async function load() {
    const text = await api.stateText()
    if (text === lastText) return
    lastText = text
    const next = api.parseState(text)
    // A few new photos are selected right away. From a whole folder only the first one is,
    // so that a test stays cheap.
    const added = next.photos.filter((p) => !seen.has(p.id))
    if (added.length) {
      if (seen.size === 0 || !next.photos.some((p) => p.id === currentId)) open(added[0].id)
      selected = new Set([...selected, ...(added.length <= 3 ? added : added.slice(0, selected.size ? 0 : 1)).map((p) => p.id)])
    }
    seen = new Set(next.photos.map((p) => p.id))
    if ([...selected].some((id) => !seen.has(id))) selected = new Set([...selected].filter((id) => seen.has(id)))
    if (next.run?.active) hideRun = false
    if (next.notice.id && next.notice.id !== lastNotice) { lastNotice = next.notice.id; say(next.notice.text) }
    app = next
  }

  onMount(() => {
    let timer: ReturnType<typeof setTimeout>
    let on = true
    const tick = async () => {
      try { await load() } catch { /* the window is closing or the next try works */ }
      if (on) timer = setTimeout(tick, app?.run?.active ? 350 : 1000)
    }
    void tick()
    return () => { on = false; clearTimeout(timer) }
  })

  async function act(f: () => Promise<unknown>) {
    try { await f(); await load() } catch (e) { say((e as Error).message) }
  }
  const screenshot = () => act(async () => {
    const { path } = await api.screenshot()
    // Without the clipboard the path is still shown.
    const copied = await navigator.clipboard.writeText(path).then(() => true, () => false)
    say(`Screenshot saved${copied ? ', path copied' : ''}: ${path}`)
  })
  function open(id: string) {
    // With one photo selected, the selection follows, so that the run is always for the photo you see.
    if (selected.size <= 1) selected = new Set([id])
    if (id === currentId) return
    currentId = id; versionId = ''; leftId = ''; spot = null
    view = { zoom: 1, x: 0.5, y: 0.5 }
  }
  function choose(v: Version) {
    const found = items.find((i) => i.version.id === v.id || i.pair?.id === v.id)
    if (found) versionId = found.version.id
    if (compare === 'grid') compare = 'slider'
  }
  const isBest = $derived(!!right && photo?.pickedId === right.id)
</script>

<!-- F8 also works while the settings are open. -->
<svelte:window onkeydown={(e) => { if (e.key === 'F8' && !e.repeat) { e.preventDefault(); void screenshot() } }} />

{#if app}
  <div class="app">

    <PhotoList photos={app.photos} current={photo?.id ?? ''} {selected} onopen={open} onselect={(s) => (selected = s)}
      onadd={(folder) => act(() => api.add(folder))} onremove={(ids) => act(() => api.remove(ids))} />

    <main id="stage" data-file-drop-target>
      <div class="tools">
        {#if photo}
          <div class="segments" role="group" aria-label="How to compare">
            <button aria-pressed={compare === 'slider'} onclick={() => (compare = 'slider')}>Slider</button>
            <button aria-pressed={compare === 'side'} onclick={() => (compare = 'side')}>Side by side</button>
            <button aria-pressed={compare === 'grid'} onclick={() => (compare = 'grid')}>All</button>
          </div>
          {#if items.some((i) => i.pair)}
            <div class="segments" role="group" aria-label="Which kind of version">
              <button aria-pressed={!detailed} onclick={() => (detailed = false)}>AI result</button>
              <button aria-pressed={detailed} onclick={() => (detailed = true)}>Original details</button>
            </div>
          {/if}
        {/if}
        <div class="right">
          <p class="num">{usd(app.spentUsd)} of {usd(app.settings.monthLimitUsd)} this month</p>
          <button onclick={screenshot} title="Saves a picture of this window and copies its path, for example for an AI agent (F8)">Screenshot</button>
          <button onclick={() => (settingsOpen = true)}>Settings</button>
        </div>
      </div>
      {#snippet status()}<p class={['message', { on: message }]} role="status">{message}</p>{/snippet}
      {#if photo}
        <Stage bind:this={stage} {photo} {left} {right} all={shown} {compare} bind:view bind:spot onselect={choose} />
        {#if spot && items.length}
          <Loupe {photo} versions={shown} {spot} onselect={choose} onclose={() => (spot = null)} />
        {/if}
        <div class="under">
          {@render status()}
          <p class="small help" title="Wheel to zoom, drag to move, click a spot to compare it, hold Space for the original.">Wheel to zoom, drag to move, click a spot to compare it, hold Space for the original.</p>
          {#if compare !== 'grid' && right && items.length > 1}
            <label class="against">Against <select bind:value={leftId}>
              <option value="">Original scan</option>
              {#each versions.filter((v) => v.id !== right.id) as v (v.id)}<option value={v.id}>{v.label}{v.details ? ', original details' : ''}</option>{/each}
            </select></label>
          {/if}
          <button onclick={() => stage?.zoomTo(1)} disabled={view.zoom === 1}>Fit</button>
          <button onclick={() => stage?.zoomTo(stage.actualSize())}>100 %</button>
        </div>
        <Strip {photo} {items} current={right} onselect={choose}>
          {#if right && compare !== 'grid'}
            <div class="about">
              <p class="num">{right.width} × {right.height}{right.costUsd ? `, ${usd(right.costUsd)}` : ''}{right.seconds ? `, ${duration(right.seconds)}` : ''}</p>
              {#if detailed && !item?.pair && item?.version.canDetails}
                <button onclick={() => act(() => api.makeDetails(photo.id, item.version.id))}>Make original details (free)</button>
              {/if}
              <button onclick={() => act(() => api.show(right.id))}>Show in folder</button>
              <button class={["best", { is: isBest }]} aria-pressed={isBest} onclick={() => act(() => api.pick(photo.id, isBest ? '' : right.id))}>{isBest ? 'Best version' : 'Pick as best'}</button>
            </div>
          {/if}
        </Strip>
      {:else}
        {@render status()}
        <div class="start">
          <h2>Drop old photos here</h2>
          <p>Photos and whole folders both work. PicMend saves every result next to the original and never changes your scans.</p>
          {#if !app.settings.hasReplicateKey && !app.settings.hasOpenAiKey}
            <p>You need a key from Replicate or OpenAI first.</p>
            <button class="main" onclick={() => (settingsOpen = true)}>Add a key</button>
          {/if}
        </div>
      {/if}
    </main>

    <aside class="side">
      {#if showRun && app.run}
        <Progress run={app.run} onopen={open} onclose={() => (hideRun = true)} onerror={say} />
      {/if}
      <div hidden={showRun} class="keep"><Setup {app} {selected} onerror={say} /></div>
    </aside>
  </div>
  {#if settingsOpen}<SettingsDialog {app} onclose={() => { settingsOpen = false; void load() }} />{/if}
{/if}

<style>
  .app { height: 100%; display: grid; grid-template: minmax(0, 1fr) / 204px minmax(0, 1fr) 336px; }
  main { position: relative; display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  main :global(:focus-visible) { outline-color: #000; }
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 10px; padding: 14px 24px 12px; }
  .right { display: flex; align-items: center; gap: 8px; margin-left: auto; }
  .right p { margin-right: 4px; white-space: nowrap; }
  /* Covers the help text, never the photo. */
  .message { position: absolute; z-index: 5; left: 24px; bottom: 0; max-width: calc(100% - 48px); }
  main > .message { bottom: 24px; }
  .message.on { padding: 7px 16px; border-radius: 12px; background: var(--ink); color: #fff; box-shadow: var(--lifted); overflow-wrap: anywhere; user-select: text; }
  .under { position: relative; display: flex; align-items: center; gap: 8px; padding: 6px 24px 0; }
  .help { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .against { display: flex; align-items: center; gap: 8px; font-weight: 600; }
  .against select { width: auto; max-width: 200px; border: 0; border-radius: 18px; min-height: 36px; padding: 4px 12px; background: var(--panel); }
  .about { flex: none; display: grid; gap: 8px; }
  .about p { text-align: center; }
  .best { font-weight: 700; }
  .best.is { color: var(--pencil); }
  .start { margin: auto; width: min(460px, 90%); padding: 44px 40px; background: #fff; box-shadow: var(--lifted); display: grid; gap: 14px; justify-items: start; }
  .start h2 { font-size: 32px; letter-spacing: -.03em; }
  .side { background: var(--panel); overflow-y: auto; min-height: 0; scrollbar-width: thin; }
  .keep:not([hidden]) { height: 100%; }
  :global(#stage.file-drop-target-active) { outline: 4px solid #fff; outline-offset: -4px; }
</style>

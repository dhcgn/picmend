<script lang="ts">
  import { onMount, tick } from 'svelte'
  import About from './lib/About.svelte'
  import * as api from './lib/api'
  import BlindTest, { type Pair } from './lib/BlindTest.svelte'
  import { crop, duration, usd } from './lib/format'
  import Notice from './lib/Notice.svelte'
  import PhotoList from './lib/PhotoList.svelte'
  import Progress from './lib/Progress.svelte'
  import Prompts from './lib/Prompts.svelte'
  import SettingsDialog from './lib/SettingsDialog.svelte'
  import Setup from './lib/Setup.svelte'
  import Shortcuts from './lib/Shortcuts.svelte'
  import Stage, { type Compare } from './lib/Stage.svelte'
  import Strip from './lib/Strip.svelte'
  import type { AppState, Mode, Photo, Version, View } from './lib/types'

  let app = $state.raw<AppState | null>(null)
  let currentId = $state(localStorage.getItem('photo') ?? '')
  let selected = $state.raw(new Set<string>())
  let versionId = $state('')
  let leftId = $state('')
  let detailed = $state(false)
  let compare = $state<Compare>('slider')
  let view = $state.raw<View>({ zoom: 1, x: 0.5, y: 0.5 })
  let spot = $state.raw<{ x: number; y: number } | null>(null)
  let settingsOpen = $state(false)
  let helpOpen = $state(false)
  let aboutOpen = $state(false)
  let panel = $state<HTMLElement>()
  let hideRun = $state(false)
  let message = $state('')
  let stage = $state<Stage>()
  let setup = $state<Setup>()
  let show = $state({ list: localStorage.getItem('list') !== 'hidden', run: localStorage.getItem('run') === 'shown' })
  let grey = $state(localStorage.getItem('grey') === '1')
  /** Shows only the original scan. */
  let scanOnly = $state(false)
  let closer = $state(1)
  let fullElement = $state<Element | null>(null)
  let prompts = $state.raw<{ mode: Mode; sceneId: string; note: string } | null>(null)
  let blind = $state.raw<Pair[] | null>(null)

  /** AI results of a photo, each with its original-details version. */
  function itemsOf(p: Photo | null) {
    const versions = p?.versions ?? []
    return versions.filter((v) => !v.details).map((version) => {
      const base = version.name.replace(/\.[^.]+$/, '')
      return { version, pair: versions.find((v) => v.details && v.name.startsWith(`${base}_original-details.`)) ?? null }
    })
  }
  const photo = $derived(app?.photos.find((p) => p.id === currentId) ?? (app?.loading ? null : app?.photos[0]) ?? null)
  /** Only the photo, on the whole screen. */
  const full = $derived(!!fullElement && !!photo)
  const versions = $derived(photo?.versions ?? [])
  const items = $derived(itemsOf(photo))
  const item = $derived(items.find((i) => i.version.id === versionId) ?? items[0] ?? null)
  const right = $derived(item && !scanOnly ? (detailed && item.pair ? item.pair : item.version) : null)
  const left = $derived(leftId && leftId !== right?.id ? (versions.find((v) => v.id === leftId) ?? null) : null)
  const shown = $derived(items.map((i) => (detailed && i.pair ? i.pair : i.version)))
  const middle = { x: 0.5, y: 0.5 }
  const mark = $derived(photo && closer > 1 && items.length ? crop(photo.width / photo.height, spot ?? middle, closer).part : null)
  const showRun = $derived(!!app?.run && (app.run.active || !hideRun))
  /** For the blind test: the selected photos, or the open one. */
  const pairs = $derived.by<Pair[]>(() => {
    const several = app?.photos.filter((p) => selected.has(p.id)) ?? []
    return (several.length > 1 ? several : photo ? [photo] : [])
      .flatMap((p) => itemsOf(p).map((i) => ({ photo: p, version: detailed && i.pair ? i.pair : i.version })))
  })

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
    // so that a test stays cheap. Photos from the last time are not selected.
    const added = next.photos.filter((p) => !seen.has(p.id))
    const fresh = added.filter((p) => !p.restored)
    if (fresh.length) {
      open(fresh[0].id)
      if (!fresh[0].versions?.length) toggle('run', true)
      selected = new Set([...selected, ...(fresh.length <= 3 ? fresh : []).map((p) => p.id)])
    } else if (added.some((p) => p.id === currentId)) open(currentId)
    else if (!next.loading && next.photos.length && !next.photos.some((p) => p.id === currentId)) open(next.photos[0].id)
    seen = new Set(next.photos.map((p) => p.id))
    if ([...selected].some((id) => !seen.has(id))) selected = new Set([...selected].filter((id) => seen.has(id)))
    if (next.run?.active) hideRun = false
    if (next.notice.id && next.notice.id !== lastNotice) { lastNotice = next.notice.id; say(next.notice.text) }
    app = next
  }

  onMount(() => {
    let timer: ReturnType<typeof setTimeout>
    let on = true
    const again = async () => {
      try { await load() } catch { /* the window is closing or the next try works */ }
      if (on) timer = setTimeout(again, app?.run?.active || aboutOpen ? 350 : 1000)
    }
    void again()
    return () => { on = false; clearTimeout(timer) }
  })

  async function act(f: () => Promise<unknown>) {
    try { await f(); await load() } catch (e) { say((e as Error).message) }
  }
  const screenshot = () => act(async () => {
    // Lets the menu disappear first.
    await new Promise((done) => setTimeout(done, 120))
    const { path } = await api.screenshot()
    // Without the clipboard the path is still shown.
    const copied = await navigator.clipboard.writeText(path).then(() => true, () => false)
    say(`Screenshot saved${copied ? ', path copied' : ''}: ${path}`)
  })
  function toggle(part: 'list' | 'run', on = !show[part]) {
    show[part] = on
    localStorage.setItem(part, on ? 'shown' : 'hidden')
  }
  $effect(() => {
    document.documentElement.classList.toggle('grey', grey)
    localStorage.setItem('grey', grey ? '1' : '')
  })
  /** The tiles show this spot. Without a spot they show the whole photo again. */
  function look(at: { x: number; y: number } | null) {
    spot = at
    closer = at ? Math.max(closer, 5) : 1
  }
  const canDetails = $derived(items.some((i) => i.pair || i.version.canDetails))
  /** Moves along the tiles, where the original is the first. The way of comparing stays. */
  function stepVersion(by: number) {
    const now = scanOnly ? -1 : items.findIndex((i) => i.version.id === item?.version.id)
    const next = Math.min(items.length - 1, Math.max(-1, now + by))
    scanOnly = next < 0
    if (next >= 0) versionId = items[next].version.id
  }
  function stepPhoto(by: number) {
    const next = app?.photos[app.photos.findIndex((p) => p.id === photo?.id) + by]
    if (next) open(next.id)
  }
  function select(all: boolean) {
    const ids = app?.photos.map((p) => p.id) ?? []
    const next = new Set(all ? (ids.every((id) => selected.has(id)) ? [] : ids) : selected)
    if (!all && photo && !next.delete(photo.id)) next.add(photo.id)
    selected = next
  }
  const pick = () => { if (photo && right) void act(() => api.pick(photo.id, isBest ? '' : right.id)) }
  const resize = () => stage?.zoomTo(view.zoom === 1 ? stage.actualSize() : 1)
  const startBlind = () => { if (pairs.length > 1) blind = pairs }
  /** Wails makes the window as large as the screen when the page asks for it. */
  const toggleFull = () => act(async () => {
    if (document.fullscreenElement) await document.exitFullscreen()
    else if (photo) await document.documentElement.requestFullscreen()
  })
  const showPrompts = () => (prompts = setup?.current() ?? null)
  async function togglePanel() {
    toggle('run')
    await tick()
    if (show.run) panel?.querySelector<HTMLElement>('button:not(:disabled), select')?.focus()
  }

  interface Shortcut { key: string; show?: string; text?: string; repeat?: boolean; run?: () => void }
  /** Every key of the main window. The help shows the rows with a text. */
  const shortcuts: Shortcut[] = [
    { key: 'ArrowRight', show: '← →', text: 'Previous or next version', repeat: true, run: () => stepVersion(1) },
    { key: 'ArrowLeft', repeat: true, run: () => stepVersion(-1) },
    { key: 'ArrowDown', show: '↑ ↓', text: 'Previous or next photo', repeat: true, run: () => stepPhoto(1) },
    { key: 'ArrowUp', repeat: true, run: () => stepPhoto(-1) },
    { key: '1', show: '1 2 3', text: 'Slider, side by side, all versions', run: () => arrange('slider') },
    { key: '2', run: () => arrange('side') },
    { key: '3', run: () => arrange('grid') },
    { key: 'f', show: 'F', text: 'Full screen on or off', run: toggleFull },
    { key: 'F11', run: toggleFull },
    { key: '', show: 'Space', text: 'Hold to see the original' }, // in Stage.svelte
    { key: 'b', show: 'B', text: 'Pick as best, or undo it', run: pick },
    { key: 'd', show: 'D', text: 'Original details on or off', run: () => { if (canDetails) detailed = !detailed } },
    { key: '+', show: '+ −', text: 'Tiles closer or wider', repeat: true, run: () => (closer = Math.min(20, closer + 1)) },
    { key: '-', repeat: true, run: () => (closer = Math.max(1, closer - 1)) },
    { key: 'z', show: 'Z', text: 'Real size or whole photo', run: resize },
    { key: '', show: 'Esc', text: 'Leave full screen or the chosen spot' }, // in the browser and in Stage.svelte
    { key: 't', show: 'T', text: 'Blind test', run: startBlind },
    { key: 'x', show: 'X', text: 'Select this photo for the run', run: () => select(false) },
    { key: 'Ctrl+a', show: 'Ctrl+A', text: 'Select all photos or none', run: () => select(true) },
    { key: 'Delete', show: 'Del', text: 'Take this photo off the list', run: () => { if (photo) void act(() => api.remove([photo.id])) } },
    { key: 'Ctrl+o', show: 'Ctrl+O', text: 'Add photos', run: () => void act(() => api.add(false)) },
    { key: 'Ctrl+Shift+o', show: 'Ctrl+Shift+O', text: 'Add a folder', run: () => void act(() => api.add(true)) },
    { key: 'n', show: 'N', text: 'Panel for new runs', run: togglePanel },
    { key: 'Ctrl+Alt+b', run: togglePanel },
    { key: 'Ctrl+b', show: 'Ctrl+B', text: 'Show or hide the photo list', run: () => toggle('list') },
    { key: 'p', show: 'P', text: 'Prompts', run: showPrompts },
    { key: 's', show: 'S', text: 'Settings', run: () => (settingsOpen = true) },
    { key: 'g', show: 'G', text: 'Grey or light background', run: () => (grey = !grey) },
    { key: 'F8', show: 'F8', text: 'Screenshot', run: screenshot },
    { key: '?', show: '?', text: 'This list', run: () => (helpOpen = true) },
    { key: 'F1', run: () => (helpOpen = true) },
    { key: 'v', show: 'V', text: 'Version and updates', run: () => (aboutOpen = true) },
  ]

  function key(e: KeyboardEvent) {
    if (e.defaultPrevented || e.metaKey) return
    const el = e.target as HTMLElement
    const letter = e.key.length === 1
    const arrow = e.key.startsWith('Arrow')
    // Shift is part of signs such as ?, so it only counts together with Ctrl.
    const name = `${e.ctrlKey ? 'Ctrl+' : ''}${e.altKey ? 'Alt+' : ''}${e.ctrlKey && e.shiftKey ? 'Shift+' : ''}${letter ? e.key.toLowerCase() : e.key}`
    // F8 also works while something else is open.
    if (name !== 'F8') {
      if (blind || settingsOpen || prompts || helpOpen || aboutOpen) return
      const menu = document.querySelector('.menu:popover-open')
      if (menu) {
        if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
        const entries = [...menu.querySelectorAll<HTMLElement>('button:not(:disabled)')]
        const at = entries.indexOf(document.activeElement as HTMLElement)
        entries.at(e.key === 'ArrowDown' ? (at + 1) % entries.length : at < 0 ? -1 : at - 1)?.focus()
        e.preventDefault()
        return
      }
      if (!e.ctrlKey) {
        // Fields keep the keys that they need themselves.
        if (el.closest('textarea, input:not([type="checkbox"], [type="range"])')) { if (e.key === 'Escape') el.blur(); return }
        if (el.closest('input[type="range"]') && arrow) return
        if (el.closest('select') && e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
      } else if (el.closest('textarea, input') && name === 'Ctrl+a') return
    }
    const found = shortcuts.find((s) => s.key === name)
    if (!found?.run) return
    // The side bars are not there in full screen.
    if (full && (found.run === togglePanel || found.key === 'Ctrl+b')) return
    e.preventDefault()
    if (!e.repeat || found.repeat) found.run()
  }
  /** After a mouse click the keys belong to the window again, not to the clicked button. */
  function clicked(e: MouseEvent) {
    const el = document.activeElement
    if (e.detail && el instanceof HTMLElement && el.matches('button, [role="slider"], input[type="checkbox"], input[type="range"]')) el.blur()
  }
  function open(id: string) {
    // With one photo selected, the selection follows, so that the run is always for the photo you see.
    if (selected.size <= 1) selected = new Set([id])
    if (id === currentId) return
    currentId = id; versionId = ''; leftId = ''; look(null)
    scanOnly = false
    localStorage.setItem('photo', id)
    view = { zoom: 1, x: 0.5, y: 0.5 }
  }
  function choose(v: Version | null) {
    scanOnly = !v
    if (compare === 'grid') compare = 'slider'
    const found = v && items.find((i) => i.version.id === v.id || i.pair?.id === v.id)
    if (found) versionId = found.version.id
  }
  function arrange(c: Compare) {
    compare = c
    scanOnly = false
  }
  const isBest = $derived(!!right && photo?.pickedId === right.id)
</script>

<svelte:window onkeydown={key} onclick={clicked} />
<svelte:document bind:fullscreenElement={fullElement} />

{#snippet against()}
  {#if items.length > 1}
    <select class="against" aria-label="Compare with" title="Compare with" bind:value={leftId}>
      <option value="">Original scan</option>
      {#each versions.filter((v) => v.id !== right?.id) as v (v.id)}<option value={v.id}>{v.label}{v.details ? ', original details' : ''}</option>{/each}
    </select>
  {:else}Original scan{/if}
{/snippet}
{#snippet about()}
  {#if right}<span title="{right.name}, {right.width} × {right.height}"><strong>{right.label}{right.details ? ', original details' : ''}</strong>
    <span class="quiet num">{[right.costUsd && usd(right.costUsd), right.seconds && duration(right.seconds)].filter(Boolean).join(', ')}</span></span>{/if}
{/snippet}

{#if app}
  <div class="app" inert={!!blind} style:grid-template-columns="{show.list && !full ? '104px' : ''} minmax(0, 1fr) {show.run && !full ? '324px' : ''}">
    <div class="slot" hidden={!show.list || full}>
      <PhotoList photos={app.photos} current={photo?.id ?? ''} {selected} onopen={open} onselect={(s) => (selected = s)}
        onadd={(folder) => act(() => api.add(folder))} onremove={(ids) => act(() => api.remove(ids))} onclear={() => act(api.clear)} />
    </div>

    <main id="stage" data-file-drop-target>
      {#if photo && full}
        <div class="top">
          <strong title={photo.folder}>{photo.name}</strong>
          <span class="quiet num">{app.photos.indexOf(photo) + 1} of {app.photos.length}</span>
          <span class="quiet">← → versions, ↑ ↓ photos</span>
          <button class="bare" onclick={toggleFull}>Leave full screen <span class="quiet small">Esc</span></button>
        </div>
      {:else}
        <header>
          <button class="bare icon" aria-pressed={show.list} aria-label="Photo list" title="{show.list ? 'Hide' : 'Show'} the photo list (Ctrl+B)" onclick={() => toggle('list')}>
            <svg viewBox="0 0 20 16" width="20" height="16" aria-hidden="true"><rect x="1" y="1" width="18" height="14" rx="3" /><path d="M7 1v14" /></svg>
          </button>
          <h1 title={photo ? `${photo.folder}\\${photo.name}` : undefined}>{photo?.name ?? 'PicMend'}</h1>
          {#if photo && items.length}
            <div class="tabs" role="group" aria-label="How to compare">
              <button title="1" aria-pressed={compare === 'slider'} onclick={() => arrange('slider')}>Slider</button>
              <button title="2" aria-pressed={compare === 'side'} onclick={() => arrange('side')}>Side by side</button>
              <button title="3" aria-pressed={compare === 'grid'} onclick={() => arrange('grid')}>All</button>
              <button disabled={pairs.length < 2} onclick={startBlind}
                title={pairs.length < 2 ? 'Needs at least two versions' : `Rate ${pairs.length} versions without seeing which model made them${selected.size > 1 ? ', from all selected photos' : ''} (T)`}>Blind test</button>
            </div>
          {/if}
          <div class="right">
            {#if app.update.version}<button class="bare" onclick={() => (aboutOpen = true)}>{app.update.state === 'downloading' ? `Updating, ${Math.round(app.update.progress * 100)} %` : `Update to ${app.update.version}`}</button>{/if}
            {#if photo}<button class="bare" title={view.zoom === 1 ? 'Show the scan in its real size (Z)' : 'Show the whole photo (Z)'} onclick={resize}>{view.zoom === 1 ? '100 %' : 'Fit'}</button>{/if}
            {#if photo}
              <button class="bare icon" aria-label="Full screen" title="Full screen (F)" onclick={toggleFull}>
                <svg viewBox="0 0 18 18" width="18" height="18" aria-hidden="true"><path d="M1 6V1h5M12 1h5v5M17 12v5h-5M6 17H1v-5" /></svg>
              </button>
            {/if}
            {#if !show.run}
              <button class="run" title="Show the panel on the right (N)" onclick={() => toggle('run')}>
                {app.run?.active ? `Running, ${Math.round(app.run.progress * 100)} %` : 'New run'}</button>
            {/if}
            <button class="bare icon more" popovertarget="more" aria-label="More" title="More">
              <svg viewBox="0 0 20 4" width="20" height="4" aria-hidden="true"><circle cx="2" cy="2" r="2" /><circle cx="10" cy="2" r="2" /><circle cx="18" cy="2" r="2" /></svg>
            </button>
            <div class="menu" id="more" popover>
              {#if right}<button popovertarget="more" onclick={() => act(() => api.show(right.id))}>Show this version in its folder</button>{/if}
              <button popovertarget="more" onclick={showPrompts}>Prompts <span class="quiet small">P</span></button>
              <button popovertarget="more" onclick={() => (grey = !grey)} title="Middle grey is better for judging colors">{grey ? 'Light background' : 'Grey background'} <span class="quiet small">G</span></button>
              <button popovertarget="more" onclick={screenshot} title="Saves a picture of this window and copies its path, for example for an AI agent">Screenshot <span class="quiet small">F8</span></button>
              <button popovertarget="more" onclick={() => (settingsOpen = true)}>Settings <span class="quiet small">S</span></button>
              <button popovertarget="more" onclick={() => (helpOpen = true)}>Keyboard shortcuts <span class="quiet small">?</span></button>
              <button popovertarget="more" onclick={() => (aboutOpen = true)}>Version {app.build.version} and updates <span class="quiet small">V</span></button>
              <p class="small quiet">Wheel zooms, dragging moves. Click a face to see it in all versions. Hold Space for the original.</p>
            </div>
            <button class="bare icon" aria-pressed={show.run} aria-label="Panel for new runs" title="{show.run ? 'Hide' : 'Show'} the panel on the right (N)" onclick={() => toggle('run')}>
              <svg viewBox="0 0 20 16" width="20" height="16" aria-hidden="true"><rect x="1" y="1" width="18" height="14" rx="3" /><path d="M13 1v14" /></svg>
            </button>
          </div>
        </header>
      {/if}
      {#if photo}
        <div class="photo">
          <Stage bind:this={stage} {photo} {left} {right} all={shown} {compare} mark={full ? null : mark} bind:view bind:spot={() => spot, look} onselect={choose} leftName={against} rightName={about} />
        </div>
        {#if !full}
          <Strip {photo} {items} {detailed} current={right} spot={spot ?? middle} {closer} onselect={choose}>
            <label class="closer">Closer <input type="range" min="1" max="20" step="0.5" bind:value={closer} /></label>
            {#if right}
              <button class={{ best: isBest }} aria-pressed={isBest} title="B" onclick={pick}>{isBest ? 'Best version' : 'Pick as best'}</button>
            {/if}
            {#if canDetails}
              <label class="details" title="Your scan with only the colors of the AI (D)"><input type="checkbox" bind:checked={detailed} /> Original details</label>
            {/if}
            {#if detailed && !item?.pair && item?.version.canDetails}
              <button class="plain small" onclick={() => act(() => api.makeDetails(photo.id, item.version.id))}>Make them (free)</button>
            {/if}
          </Strip>
        {/if}
      {:else if app.loading}
        <p class="wait">Opening your photos…</p>
      {:else}
        <div class="start">
          <h2>Drop old photos here</h2>
          <p>Photos and whole folders both work. PicMend saves every result next to the original and never changes your scans.</p>
          <div>
            <button class="main" onclick={() => act(() => api.add(false))}>Add photos</button>
            <button onclick={() => act(() => api.add(true))}>Add a folder</button>
          </div>
          {#if !app.settings.hasReplicateKey && !app.settings.hasOpenAiKey}
            <p>To restore photos, you also need a key from Replicate or OpenAI. <button class="plain" onclick={() => (settingsOpen = true)}>Add a key</button></p>
          {/if}
          <Notice />
        </div>
      {/if}
      <p class={['message', { on: message }]} role="status">{message}</p>
    </main>

    <aside class="side" bind:this={panel} hidden={!show.run || full} aria-label="New run">
      {#if showRun && app.run}
        <Progress run={app.run} onopen={open} onclose={() => (hideRun = true)} onerror={say} />
      {/if}
      <div hidden={showRun} class="keep"><Setup bind:this={setup} {app} {selected} onerror={say} onnotice={() => (settingsOpen = true)} onprompts={(p) => (prompts = p)} /></div>
    </aside>
  </div>
  {#if blind}
    <BlindTest pairs={blind} onclose={() => (blind = null)}
      onpick={(best) => act(async () => { for (const b of best) await api.pick(b.photo.id, b.version.id) })} />
  {/if}
  {#if prompts}<Prompts {app} {...prompts} onclose={() => { prompts = null; void load() }} />{/if}
  {#if helpOpen}<Shortcuts rows={shortcuts} onclose={() => (helpOpen = false)} />{/if}
  {#if aboutOpen}<About {app} onclose={() => (aboutOpen = false)} />{/if}
  {#if settingsOpen}<SettingsDialog {app} onclose={() => { settingsOpen = false; void load() }} />{/if}
{/if}

<style>
  .app { height: 100%; display: grid; grid-template-rows: minmax(0, 1fr); }
  .slot:not([hidden]) { display: contents; }
  main { position: relative; display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  header { display: flex; align-items: center; gap: 8px 24px; padding: 18px 24px 14px 16px; }
  .top { display: flex; align-items: center; gap: 14px; padding: 2px 12px 2px 28px; white-space: nowrap; }
  .top strong { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .top button { margin-left: auto; }
  h1 { flex: 1 1 0; min-width: 0; margin-left: -16px; font-size: 18px; font-weight: 700; letter-spacing: -.02em; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .right { flex: 1 1 0; display: flex; align-items: center; justify-content: flex-end; gap: 4px; white-space: nowrap; }
  .run { flex: none; background: var(--ink); color: #fff; padding: 4px 20px; }
  .run:hover:not(:disabled) { background: #000; }
  .icon { display: grid; place-items: center; flex: none; width: 40px; padding: 0; }
  .icon rect, .icon path { fill: none; stroke: currentColor; stroke-width: 1.6; }
  .more { anchor-name: --more; }
  #more { position-anchor: --more; top: anchor(bottom); right: anchor(right); }
  .photo { flex: 1; min-height: 0; display: flex; padding: 0 28px; }
  .against { width: auto; max-width: 100%; field-sizing: content; border: 0; background: none; padding: 0; min-height: 28px; cursor: pointer; }
  .closer { display: grid; gap: 1px; font-size: 14px; }
  .closer input { width: 100%; height: 26px; }
  .best { color: var(--pencil); }
  .details { display: flex; align-items: center; gap: 8px; font-size: 14px; cursor: pointer; }
  /* Covers the names of the tiles for a moment, never the photo. */
  .message { position: absolute; z-index: 5; left: 50%; translate: -50%; bottom: 10px; width: max-content; max-width: calc(100% - 48px); pointer-events: none; }
  .message.on { padding: 9px 18px; border-radius: 14px; background: var(--ink); color: #fff; overflow-wrap: anywhere; }
  .wait { margin: auto; }
  .start { margin: auto; width: min(520px, 88%); padding-bottom: 60px; display: grid; gap: 18px; justify-items: start; }
  .start h2 { font-size: 40px; letter-spacing: -.035em; }
  .start p { font-size: 16px; }
  .start div { display: flex; align-items: center; gap: 10px; }
  .side { overflow-y: auto; min-height: 0; scrollbar-width: thin; }
  .keep:not([hidden]) { height: 100%; }
  :global(#stage.file-drop-target-active) { outline: 4px solid var(--ink); outline-offset: -4px; }
</style>

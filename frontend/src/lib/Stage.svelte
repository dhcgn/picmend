<script lang="ts">
  import { imageUrl } from './api'
  import { BORDER, fitWidth } from './format'
  import Pane from './Pane.svelte'
  import type { Photo, Version, View } from './types'

  export type Compare = 'slider' | 'side' | 'grid'
  interface Props {
    photo: Photo
    left: Version | null
    right: Version | null
    all: Version[]
    compare: Compare
    view: View
    spot: { x: number; y: number } | null
    onselect: (v: Version) => void
  }
  let { photo, left, right, all, compare, view = $bindable(), spot = $bindable(), onselect }: Props = $props()

  const ratio = $derived(photo.width / photo.height)
  const originalName = 'Original scan'
  let stage = $state<HTMLElement>()
  let divider = $state(0.5)
  let peek = $state(false)

  let stageWidth = $state(1)
  let stageHeight = $state(1)
  let holdHeight = $state(1)
  /** Size of the print in the slider at zoom 1, for the captions and the divider. */
  const printWidth = $derived(fitWidth(stageWidth, holdHeight, ratio) + 2 * BORDER)
  const printHeight = $derived((printWidth - 2 * BORDER) / ratio + 2 * BORDER)
  /** The number of columns that shows the pictures as large as possible. */
  const columns = $derived.by(() => {
    const n = all.length + 1
    let best = 1, size = 0
    for (let c = 1; c <= n; c++) {
      const width = fitWidth(stageWidth / c, stageHeight / Math.ceil(n / c) - 30, ratio)
      if (width > size) { size = width; best = c }
    }
    return best
  })

  /** Where the names in the grid go: right below the prints, or at the bottom when zoomed in. */
  const nameTop = $derived.by(() => {
    const c = compare === 'grid' ? columns : 2
    const rows = compare === 'grid' ? Math.ceil((all.length + 1) / c) : 1
    const width = (stageWidth - 14 * (c - 1)) / c, hold = (stageHeight - 6 * (rows - 1)) / rows - 30
    return view.zoom > 1 ? hold + 2 : hold / 2 + fitWidth(width, hold, ratio) / ratio / 2 + BORDER + 8
  })

  const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v))

  /** Position in the photo (0 to 1) below the pointer, for the pane it is over. */
  function locate(e: MouseEvent) {
    const pane = (e.target as HTMLElement).closest('[data-pane]') ?? stage!
    const r = pane.getBoundingClientRect()
    const width = fitWidth(r.width, r.height, ratio) * view.zoom
    const height = width / ratio
    return {
      x: view.x + (e.clientX - r.left - r.width / 2) / width,
      y: view.y + (e.clientY - r.top - r.height / 2) / height,
      width, height,
    }
  }

  export function zoomTo(zoom: number, at?: { x: number; y: number }) {
    zoom = clamp(zoom, 1, 24)
    if (zoom === 1) { view = { zoom: 1, x: 0.5, y: 0.5 }; return }
    if (!at) { view = { ...view, zoom }; return }
    // Keep the point below the pointer where it is.
    const k = view.zoom / zoom
    view = { zoom, x: clamp(at.x + (view.x - at.x) * k, 0, 1), y: clamp(at.y + (view.y - at.y) * k, 0, 1) }
  }

  /** Zoom at which one pixel of the scan is one pixel on the screen. */
  export function actualSize() {
    const r = (stage!.querySelector('[data-pane]') ?? stage!).getBoundingClientRect()
    return photo.width / devicePixelRatio / fitWidth(r.width, r.height, ratio)
  }

  function wheel(e: WheelEvent) {
    e.preventDefault()
    zoomTo(view.zoom * Math.exp(-e.deltaY * 0.0015), locate(e))
  }

  let drag: { x: number; y: number; moved: boolean; what: 'pan' | 'divider' } | null = null

  function down(e: PointerEvent) {
    if (e.button !== 0) return
    const what = (e.target as HTMLElement).closest('.divider') ? 'divider' : 'pan'
    drag = { x: e.clientX, y: e.clientY, moved: false, what }
    stage!.setPointerCapture(e.pointerId)
  }
  function move(e: PointerEvent) {
    if (!drag) return
    if (drag.what === 'divider') {
      const r = stage!.getBoundingClientRect()
      divider = clamp((e.clientX - r.left) / r.width, 0, 1)
      return
    }
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y
    if (!drag.moved && Math.hypot(dx, dy) < 4) return
    const at = locate(e)
    if (view.zoom > 1) view = { ...view, x: clamp(view.x - dx / at.width, 0, 1), y: clamp(view.y - dy / at.height, 0, 1) }
    drag = { ...drag, x: e.clientX, y: e.clientY, moved: true }
  }
  function up(e: PointerEvent) {
    if (drag && !drag.moved && drag.what === 'pan') {
      // The pointer is captured, so look up what is really below it.
      const el = document.elementFromPoint(e.clientX, e.clientY)
      const pane = el?.closest('[data-pane]')
      if (pane) {
        const r = pane.getBoundingClientRect()
        const width = fitWidth(r.width, r.height, ratio) * view.zoom
        const x = view.x + (e.clientX - r.left - r.width / 2) / width
        const y = view.y + (e.clientY - r.top - r.height / 2) / (width / ratio)
        spot = x >= 0 && x <= 1 && y >= 0 && y <= 1 ? { x, y } : null
      }
    }
    drag = null
  }

  function key(e: KeyboardEvent) {
    const el = e.target as HTMLElement
    if (el.closest('input, textarea, select, dialog')) return
    if (e.code === 'Space' && !el.closest('button')) {
      peek = e.type === 'keydown'
      e.preventDefault()
    } else if (e.type === 'keydown' && e.key === 'Escape') spot = null
  }
  function dividerKey(e: KeyboardEvent) {
    const step = { ArrowLeft: -0.02, ArrowRight: 0.02 }[e.key]
    if (step) { divider = clamp(divider + step, 0, 1); e.preventDefault() }
  }
</script>

<svelte:window onkeydown={key} onkeyup={key} onblur={() => (peek = false)} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="stage" bind:this={stage} bind:clientWidth={stageWidth} bind:clientHeight={stageHeight} onwheel={wheel} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={() => (drag = null)}>
  {#if compare === 'grid'}
    <div class="grid" style:--name="{nameTop}px" style:grid-template-columns="repeat({columns}, 1fr)">
      <div class="cell">
        <div class="hold" data-pane><Pane src={imageUrl(photo, view.zoom > 2 ? undefined : 1600)} alt={originalName} {ratio} {view} /></div>
        <span class="name">{originalName}</span>
      </div>
      {#each all as v (v.id)}
        <div class="cell">
          <div class="hold" data-pane><Pane src={imageUrl(peek ? photo : v, view.zoom > 2 ? undefined : 1600)} alt={v.label} {ratio} {view} /></div>
          <button class="name" onpointerdown={(e) => e.stopPropagation()} onclick={() => onselect(v)}>{v.label}{v.details ? ', original details' : ''}</button>
        </div>
      {/each}
    </div>
  {:else if !right}
    <div class="hold all" data-pane><Pane src={imageUrl(photo)} alt={originalName} {ratio} {view} /></div>
  {:else if compare === 'side'}
    <div class="grid two" style:--name="{nameTop}px">
      <div class="cell">
        <div class="hold" data-pane><Pane src={imageUrl(left ?? photo)} alt={left?.label ?? originalName} {ratio} {view} /></div>
        <span class="name">{left?.label ?? originalName}</span>
      </div>
      <div class="cell">
        <div class="hold" data-pane><Pane src={imageUrl(peek ? photo : right)} alt={right.label} {ratio} {view} /></div>
        <span class="name">{peek ? originalName : right.label}</span>
      </div>
    </div>
  {:else}
    <div class="hold" data-pane bind:clientHeight={holdHeight}>
      <Pane src={imageUrl(left ?? photo)} alt={left?.label ?? originalName} {ratio} {view} />
      {#if !peek}
        <Pane src={imageUrl(right)} alt={right.label} {ratio} {view} clip={divider} />
        <div class="divider" style:left="{divider * 100}%" style:--height={view.zoom > 1 ? '100%' : `${printHeight}px`} role="slider" tabindex="0" aria-label="Divider between the two pictures" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(divider * 100)} onkeydown={dividerKey}></div>
      {/if}
    </div>
    <div class="names" style:width="{view.zoom > 1 ? stageWidth - 48 : printWidth}px">
      <span>{left?.label ?? originalName}</span>
      {#if !peek}<span>{right.label}{right.details ? ', original details' : ''}</span>{/if}
    </div>
  {/if}
</div>

<style>
  .stage { position: relative; flex: 1; min-height: 0; overflow: hidden; touch-action: none; cursor: crosshair; }
  .hold { position: absolute; inset: 0 0 30px; overflow: hidden; }
  .hold.all { bottom: 0; }
  .names { position: absolute; bottom: 0; left: 50%; translate: -50%; max-width: 100%; display: flex; justify-content: space-between; gap: 20px; line-height: 26px; font-weight: 600; pointer-events: none; }
  .names span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .grid { position: absolute; inset: 0; display: grid; gap: 6px 14px; grid-auto-rows: 1fr; }
  .grid.two { grid-template-columns: 1fr 1fr; }
  .cell { position: relative; min-width: 0; min-height: 0; }
  .name {
    position: absolute; left: 50%; translate: -50%; top: var(--name); max-width: 100%; min-height: 0; line-height: 26px;
    padding: 0 10px; border: 0; background: none; font-weight: 600; pointer-events: none;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  button.name { pointer-events: auto; }
  .divider { position: absolute; top: 50%; translate: 0 -50%; height: var(--height); max-height: 100%; width: 37px; margin-left: -18px; cursor: ew-resize; }
  .divider::before { content: ''; position: absolute; inset: 0 17px 0 18px; background: #fff; }
  .divider::after {
    content: ''; position: absolute; left: 0; top: 50%; width: 37px; height: 37px; margin-top: -18px; border-radius: 50%;
    box-shadow: 0 1px 6px rgb(0 0 0 / .4);
    background: #fff url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 18 12' fill='none' stroke='%231b1b1b' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M5 1 1 6l4 5M13 1l4 5-4 5'/%3E%3C/svg%3E") center / 18px no-repeat;
  }
</style>

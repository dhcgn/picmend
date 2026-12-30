<script lang="ts">
  import type { Snippet } from 'svelte'
  import { imageUrl } from './api'
  import { fitWidth, type Part } from './format'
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
    mark?: Part | null
    onselect: (v: Version) => void
    /** Captions in place of the plain names. */
    leftName?: Snippet
    rightName?: Snippet
  }
  let { photo, left, right, all, compare, view = $bindable(), spot = $bindable(), mark, onselect, leftName, rightName }: Props = $props()

  const ratio = $derived(photo.width / photo.height)
  const originalName = 'Original scan'
  let stage = $state<HTMLElement>()
  let peek = $state(false)

  let stageWidth = $state(1)
  let stageHeight = $state(1)
  /** Height for the names below the pictures, the same as in the styles. */
  const NAME = 38
  /** Size of the photo in the slider at zoom 1, for the captions and the divider. */
  const photoWidth = $derived(fitWidth(stageWidth, stageHeight - NAME, ratio))
  /** Position of the slider, 0 to 1. It never leaves the photo. */
  let dragged = $state(0.5)
  const divider = $derived.by(() => {
    const edge = view.zoom > 1 ? 0 : (1 - photoWidth / stageWidth) / 2
    return clamp(dragged, edge, 1 - edge)
  })
  /** The number of columns that shows the pictures as large as possible. */
  const columns = $derived.by(() => {
    const n = all.length + 1
    let best = 1, size = 0
    for (let c = 1; c <= n; c++) {
      const width = fitWidth(stageWidth / c, stageHeight / Math.ceil(n / c) - NAME, ratio)
      if (width > size) { size = width; best = c }
    }
    return best
  })

  /** Where the names go: right below the photos, or at the bottom when zoomed in. */
  const nameTop = $derived.by(() => {
    const c = compare === 'grid' ? columns : compare === 'side' ? 2 : 1
    const rows = compare === 'grid' ? Math.ceil((all.length + 1) / c) : 1
    const width = (stageWidth - 14 * (c - 1)) / c, hold = (stageHeight - 6 * (rows - 1)) / rows - NAME
    return 6 + (view.zoom > 1 ? hold : hold / 2 + fitWidth(width, hold, ratio) / ratio / 2)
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
      dragged = clamp((e.clientX - r.left) / r.width, 0, 1)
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
    if (step) { dragged = divider + step; e.preventDefault() }
  }
</script>

<svelte:window onkeydown={key} onkeyup={key} onblur={() => (peek = false)} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="stage" bind:this={stage} bind:clientWidth={stageWidth} bind:clientHeight={stageHeight} onwheel={wheel} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={() => (drag = null)}>
  {#if compare === 'grid'}
    <div class="grid" style:--name="{nameTop}px" style:grid-template-columns="repeat({columns}, 1fr)">
      <div class="cell">
        <div class="hold" data-pane><Pane src={imageUrl(photo, view.zoom > 2 ? undefined : 1600)} alt={originalName} {ratio} {view} {mark} /></div>
        <span class={['name', { on: !right }]}>{originalName}</span>
      </div>
      {#each all as v (v.id)}
        <div class="cell">
          <div class="hold" data-pane><Pane src={imageUrl(peek ? photo : v, view.zoom > 2 ? undefined : 1600)} alt={v.label} {ratio} {view} {mark} /></div>
          <button class={['name', { on: v.id === right?.id }]} onpointerdown={(e) => e.stopPropagation()} onclick={() => onselect(v)}>{v.label}{v.details ? ', original details' : ''}</button>
        </div>
      {/each}
    </div>
  {:else if !right}
    <div class="hold" data-pane><Pane src={imageUrl(photo)} alt={originalName} {ratio} {view} {mark} /></div>
  {:else if compare === 'side'}
    <div class="grid two" style:--name="{nameTop}px">
      <div class="cell">
        <div class="hold" data-pane><Pane src={imageUrl(left ?? photo)} alt={left?.label ?? originalName} {ratio} {view} {mark} /></div>
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <span class="name" onpointerdown={(e) => e.stopPropagation()}>{#if leftName}{@render leftName()}{:else}{left?.label ?? originalName}{/if}</span>
      </div>
      <div class="cell">
        <div class="hold" data-pane><Pane src={imageUrl(peek ? photo : right)} alt={right.label} {ratio} {view} {mark} /></div>
        <span class="name">{#if peek}{originalName}{:else if rightName}{@render rightName()}{:else}{right.label}{/if}</span>
      </div>
    </div>
  {:else}
    <div class="hold" data-pane>
      <Pane src={imageUrl(left ?? photo)} alt={left?.label ?? originalName} {ratio} {view} {mark} />
      {#if !peek}
        <Pane src={imageUrl(right)} alt={right.label} {ratio} {view} {mark} clip={divider} />
        <div class="divider" style:left="{divider * 100}%" style:--height={view.zoom > 1 ? '100%' : `${photoWidth / ratio}px`} role="slider" tabindex="0" aria-label="Divider between the two pictures" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(divider * 100)} onkeydown={dividerKey}></div>
      {/if}
    </div>
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="names" style:top="{nameTop}px" style:width="{view.zoom > 1 ? stageWidth : photoWidth}px" onpointerdown={(e) => e.stopPropagation()}>
      <span>{#if leftName}{@render leftName()}{:else}{left?.label ?? originalName}{/if}</span>
      {#if !peek}<span>{#if rightName}{@render rightName()}{:else}{right.label}{/if}</span>{/if}
    </div>
  {/if}
</div>

<style>
  .stage { position: relative; flex: 1; min-height: 0; overflow: hidden; touch-action: none; cursor: crosshair; }
  .hold { position: absolute; inset: 0 0 38px; overflow: hidden; }
  .names { position: absolute; left: 50%; translate: -50%; min-width: min(420px, 100%); max-width: 100%; display: flex; justify-content: space-between; gap: 20px; line-height: 28px; cursor: default; }
  .names > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .grid { position: absolute; inset: 0; display: grid; gap: 6px 14px; grid-auto-rows: 1fr; }
  .grid.two { grid-template-columns: 1fr 1fr; }
  .cell { position: relative; min-width: 0; min-height: 0; }
  .name {
    position: absolute; left: 50%; translate: -50%; top: var(--name); max-width: 100%; min-height: 0; line-height: 28px;
    padding: 0 10px; border: 0; background: none; font-weight: 500; cursor: default;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  button.name { cursor: pointer; }
  .name.on { background: var(--sheet); }
  .divider { position: absolute; top: 50%; translate: 0 -50%; height: var(--height); max-height: 100%; width: 37px; margin-left: -18px; cursor: ew-resize; }
  .divider::before { content: ''; position: absolute; inset: 0 17px 0 18px; background: #fff; }
  .divider::after {
    content: ''; position: absolute; left: 13px; top: 50%; width: 12px; height: 48px; margin-top: -24px; border-radius: 6px;
    background: #fff; box-shadow: 0 1px 5px rgb(0 0 0 / .45);
  }
</style>

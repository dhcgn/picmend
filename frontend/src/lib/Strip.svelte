<script lang="ts">
  import type { Snippet } from 'svelte'
  import { imageUrl } from './api'
  import { crop } from './format'
  import type { Photo, Version } from './types'

  interface Props {
    children: Snippet
    photo: Photo
    /** One entry per AI result; pair is its original-details version. */
    items: { version: Version; pair: Version | null }[]
    current: Version | null
    detailed: boolean
    spot: { x: number; y: number }
    /** How much the tiles are enlarged around the spot. */
    closer: number
    onselect: (v: Version | null) => void
  }
  let { photo, items, current, detailed, spot, closer, onselect, children }: Props = $props()
  const place = $derived(crop(photo.width / photo.height, spot, closer).photo)
  // Small previews are enough until a tile shows more pixels than they have.
  const side = $derived(closer <= 1 ? 480 : closer <= 3 ? 1600 : undefined)
  let row = $state<HTMLElement>()
  const currentId = $derived(current?.id)
  // With the arrow keys the chosen tile can be outside of the visible part.
  $effect(() => {
    void currentId
    const on = row?.querySelector<HTMLElement>('[aria-pressed="true"]')
    on?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    if (row?.contains(document.activeElement)) on?.focus({ preventScroll: true })
  })
  const isOne = (id: string | undefined, version: Version, pair: Version | null) => !!id && (id === version.id || id === pair?.id)
</script>

{#snippet tile(picture: { id: string; stamp: number }, on: boolean, best: boolean)}
  <span class={['tile', { on }]}>
    <span class="cut"><img src={imageUrl(picture, side)} alt="" draggable="false" style:left="{place.left * 100}%" style:top="{place.top * 100}%" style:width="{place.width * 100}%" style:height="{place.height * 100}%" /></span>
    {#if best}
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" role="img" aria-label="Best version"><path d="M58 4C30 0 5 16 4 49c-1 30 23 47 48 46 27-1 45-20 44-47C95 18 71 2 43 9" /></svg>
    {/if}
  </span>
{/snippet}

<div class="strip">
  {#if items.length}
    <div class="tiles" bind:this={row} onwheel={(e) => (e.currentTarget.scrollLeft += e.deltaY)}>
      <button class="one" aria-pressed={!current} onclick={() => onselect(null)}>{@render tile(photo, !current, false)}<span class="label">Original scan</span></button>
      {#each items as { version, pair } (version.id)}
        <button class="one" aria-pressed={isOne(current?.id, version, pair)} onclick={() => onselect(version)} title={version.name}>
          {@render tile(detailed && pair ? pair : version, isOne(current?.id, version, pair), isOne(photo.pickedId, version, pair))}
          <span class="label">{version.label}</span>{#if version.kind === 'colorized'}<span class="label kind">Colorized</span>{/if}
        </button>
      {/each}
    </div>
    <div class="side">{@render children()}</div>
  {:else}
    <p>No versions yet. Open <strong>New run</strong> to choose models.</p>
  {/if}
</div>

<style>
  .strip { --tile: clamp(104px, 18vh, 170px); display: flex; justify-content: center; gap: 12px; padding: 4px 28px 16px; flex: none; }
  .strip > p { padding: 20px 0 24px; }
  /* The space is for the ring and the frame of the current tile. */
  .tiles { display: flex; align-items: flex-start; gap: 18px; min-width: 0; overflow-x: auto; padding: 9px; scrollbar-width: thin; }
  .one { scroll-margin: 9px; width: var(--tile); flex: 0 1 auto; min-width: 96px; min-height: 0; padding: 0; border: 0; border-radius: 14px; background: none; text-align: left; }
  .one:hover:not(:disabled) { background: none; box-shadow: none; }
  .tile { position: relative; display: block; }
  .cut { position: relative; display: block; aspect-ratio: 1; border-radius: 14px; overflow: hidden; background: rgb(0 0 0 / .08); }
  .on .cut { outline: 3px solid var(--ink); outline-offset: 3px; }
  .one:hover .tile:not(.on) .cut { outline: 2px solid rgb(0 0 0 / .35); outline-offset: 3px; }
  img { position: absolute; max-width: none; }
  svg { position: absolute; inset: -6px; width: calc(100% + 12px); height: calc(100% + 12px); overflow: visible; pointer-events: none; }
  path { fill: none; stroke: var(--pencil); stroke-width: 4; stroke-linecap: round; vector-effect: non-scaling-stroke; stroke-dasharray: 900; animation: draw .4s ease-out; }
  @keyframes draw { from { stroke-dashoffset: 900; } to { stroke-dashoffset: 0; } }
  @media (prefers-reduced-motion: reduce) { path { animation: none; } }
  .label { display: block; padding-top: 10px; font-size: 14px; font-weight: 500; line-height: 1.2; overflow-wrap: anywhere; }
  .one[aria-pressed='true'] .label { font-weight: 700; }
  .one .kind { padding-top: 2px; font-weight: 400; color: var(--soft); }
  .side { flex: none; width: 168px; padding: 9px 0 0 9px; display: flex; flex-direction: column; gap: 9px; }
</style>

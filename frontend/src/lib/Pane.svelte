<script lang="ts">
  import { BORDER, fitWidth } from './format'
  import type { View } from './types'

  interface Props {
    src: string
    alt: string
    /** Width divided by height of the original. Results are laid over it exactly. */
    ratio: number
    view: View
    /** Shows only the part to the right of this position (0 to 1). */
    clip?: number
  }
  let { src, alt, ratio, view, clip }: Props = $props()

  let w = $state(0)
  let h = $state(0)
  const width = $derived(fitWidth(w, h, ratio) * view.zoom)
  const height = $derived(width / ratio)
  const left = $derived(w / 2 - view.x * width)
  const top = $derived(h / 2 - view.y * height)
</script>

<div class="pane" bind:clientWidth={w} bind:clientHeight={h} style:clip-path={clip === undefined ? undefined : `inset(0 0 0 ${clip * 100}%)`}>
  {#if w && h}
    <img {src} {alt} draggable="false" class={{ base: clip === undefined }} style:--border="{BORDER}px" style:width="{width}px" style:height="{height}px" style:transform="translate({left}px, {top}px)" />
  {/if}
</div>

<style>
  .pane { position: absolute; inset: 0; overflow: hidden; }
  img { position: absolute; left: 0; top: 0; max-width: none; transform-origin: 0 0; box-shadow: 0 0 0 var(--border) #fff; }
  /* Only the lower picture has the shadow, otherwise it would be twice as dark on one side. */
  .base { box-shadow: 0 0 0 var(--border) #fff, 0 3px 11px var(--border) rgb(0 0 0 / .45); }
</style>

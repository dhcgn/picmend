<script lang="ts">
  import { fitWidth, type Part } from './format'
  import type { View } from './types'

  interface Props {
    src: string
    alt: string
    /** Width divided by height of the original. Results are laid over it exactly. */
    ratio: number
    view: View
    /** Shows only the part to the right of this position (0 to 1). */
    clip?: number
    /** Frame around the part that the tiles show. */
    mark?: Part | null
  }
  let { src, alt, ratio, view, clip, mark }: Props = $props()

  let w = $state(0)
  let h = $state(0)
  const width = $derived(fitWidth(w, h, ratio) * view.zoom)
  const height = $derived(width / ratio)
  const left = $derived(w / 2 - view.x * width)
  const top = $derived(h / 2 - view.y * height)
</script>

<div class="pane" bind:clientWidth={w} bind:clientHeight={h} style:clip-path={clip === undefined ? undefined : `inset(0 0 0 ${clip * 100}%)`}>
  {#if w && h}
    <img {src} {alt} draggable="false" style:width="{width}px" style:height="{height}px" style:transform="translate({left}px, {top}px)" />
    {#if mark}
      <span class="mark" style:left="{left + mark.left * width}px" style:top="{top + mark.top * height}px" style:width="{mark.width * width}px" style:height="{mark.height * height}px"></span>
    {/if}
  {/if}
</div>

<style>
  .pane { position: absolute; inset: 0; overflow: hidden; }
  img { position: absolute; left: 0; top: 0; max-width: none; transform-origin: 0 0; }
  .mark { position: absolute; border: 2px solid #fff; border-radius: 10px; box-shadow: 0 0 0 1px rgb(0 0 0 / .5), inset 0 0 0 1px rgb(0 0 0 / .3); pointer-events: none; }
</style>

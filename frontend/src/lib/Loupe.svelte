<script lang="ts">
  import { imageUrl } from './api'
  import Pane from './Pane.svelte'
  import type { Photo, Version } from './types'

  interface Props {
    photo: Photo
    versions: Version[]
    spot: { x: number; y: number }
    onselect: (v: Version) => void
    onclose: () => void
  }
  let { photo, versions, spot, onselect, onclose }: Props = $props()
  let zoom = $state(8)
  const ratio = $derived(photo.width / photo.height)
  const view = $derived({ zoom, x: spot.x, y: spot.y })
</script>

<section class="loupe" aria-label="The same spot in all versions">
  <div class="bar">
    <h2>The same spot in all versions</h2>
    <label class="zoom">Zoom <input type="range" min="3" max="24" step="1" bind:value={zoom} /></label>
    <button class="line" onclick={onclose}>Close</button>
  </div>
  <div class="row">
    <div class="tile"><div class="hold"><Pane src={imageUrl(photo)} alt="Original scan" {ratio} {view} /></div><span>Original scan</span></div>
    {#each versions as v (v.id)}
      <button class="tile" onclick={() => onselect(v)}>
        <span class="hold"><Pane src={imageUrl(v)} alt={v.label} {ratio} {view} /></span><span>{v.label}</span>
      </button>
    {/each}
  </div>
</section>

<style>
  .loupe { background: var(--panel); border-radius: 12px; margin: 8px 24px 0; padding: 12px 16px 14px; flex: none; box-shadow: var(--shadow); }
  .bar { display: flex; align-items: center; gap: 16px; margin-bottom: 8px; }
  h2 { margin-right: auto; }
  .zoom { display: flex; align-items: center; gap: 8px; }
  input { accent-color: var(--ink); }
  .row { display: flex; align-items: flex-start; gap: 8px; overflow-x: auto; }
  .tile { flex: 1 0 150px; max-width: 260px; padding: 0; border: 0; border-radius: 0; background: none; text-align: left; font-size: 14px; font-weight: 600; line-height: 1.3; }
  .hold { display: block; position: relative; height: clamp(120px, 19vh, 190px); background: var(--booth); margin-bottom: 4px; overflow: hidden; }
</style>

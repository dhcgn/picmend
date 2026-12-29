<script lang="ts">
  import { imageUrl } from './api'
  import type { Snippet } from 'svelte'
  import type { Photo, Version } from './types'

  interface Props {
    children: Snippet
    photo: Photo
    /** One entry per AI result; pair is its original-details version. */
    items: { version: Version; pair: Version | null }[]
    current: Version | null
    onselect: (v: Version) => void
  }
  let { photo, items, current, onselect, children }: Props = $props()
  const groups = $derived([
    { title: 'Restored', list: items.filter((i) => i.version.kind === 'restored') },
    { title: 'Colorized', list: items.filter((i) => i.version.kind === 'colorized') },
  ].filter((g) => g.list.length))
  const isOne = (id: string | undefined, version: Version, pair: Version | null) => !!id && (id === version.id || id === pair?.id)
</script>

<div class="strip">
  <div class="groups">
  {#each groups as g (g.title)}
    <section>
      <h3>{g.title}</h3>
      <div class="row">
        {#each g.list as { version, pair } (version.id)}
          <button class={["frame", { on: isOne(current?.id, version, pair) }]} aria-pressed={isOne(current?.id, version, pair)} onclick={() => onselect(version)} title={version.name}>
            <span class="pic">
              <img class="print" src={imageUrl(version, 320)} alt="" loading="lazy" draggable="false" />
              {#if isOne(photo.pickedId, version, pair)}
                <svg viewBox="0 0 100 70" preserveAspectRatio="none" role="img" aria-label="Best version"><path d="M58 5C31 1 6 12 5 34c-1 21 23 32 47 31 26-1 44-14 43-33C94 13 71 3 44 8" /></svg>
              {/if}
            </span>
            <span class="label">{version.label}</span>
          </button>
        {/each}
      </div>
    </section>
  {:else}
    <p>No versions yet. Choose models on the right and run them.</p>
  {/each}
  </div>
  {@render children()}
</div>

<style>
  .strip { display: flex; align-items: flex-end; gap: 24px; padding: 6px 24px 16px; flex: none; }
  .groups { flex: 1; min-width: 0; display: flex; gap: 28px; overflow-x: auto; margin: 0 -12px; padding: 12px 12px 4px; }
  h3 { font-size: 13px; margin-bottom: 16px; }
  .row { display: flex; gap: 20px; align-items: flex-end; }
  .frame { max-width: 150px; padding: 0; border: 0; border-radius: 0; background: none; text-align: left; flex: none; transition: transform .15s ease-out; }
  .frame:hover:not(:disabled) { background: none; }
  .frame.on { transform: translateY(-6px); }
  .pic { position: relative; display: block; width: fit-content; }
  /* The print has the shape of the photo. */
  img { max-height: 90px; max-width: 150px; min-width: 50px; min-height: 40px; object-fit: contain; }
  .on img { box-shadow: var(--lifted); }
  svg { position: absolute; inset: -8px; width: calc(100% + 16px); height: calc(100% + 16px); overflow: visible; }
  path { fill: none; stroke: var(--pencil); stroke-width: 4; stroke-linecap: round; vector-effect: non-scaling-stroke; stroke-dasharray: 700; animation: draw .4s ease-out; }
  @keyframes draw { from { stroke-dashoffset: 700; } to { stroke-dashoffset: 0; } }
  @media (prefers-reduced-motion: reduce) { path { animation: none; } }
  .label { display: block; margin-top: 10px; font-size: 14px; font-stretch: 85%; font-weight: 500; line-height: 1.2; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .on .label { font-weight: 700; }
</style>

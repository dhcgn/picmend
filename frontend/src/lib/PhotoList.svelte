<script lang="ts">
  import { imageUrl } from './api'
  import { plural } from './format'
  import type { Photo } from './types'

  interface Props {
    photos: Photo[]
    current: string
    selected: Set<string>
    onopen: (id: string) => void
    onselect: (ids: Set<string>) => void
    onadd: (folder: boolean) => void
    onremove: (ids: string[]) => void
    onclear: () => void
  }
  let { photos, current, selected, onopen, onselect, onadd, onremove, onclear }: Props = $props()
  let sure = $state(false)
  let list = $state<HTMLElement>()
  $effect(() => {
    void current
    const on = list?.querySelector<HTMLElement>('[aria-current="true"]')
    on?.scrollIntoView({ block: 'nearest' })
    if (document.activeElement?.matches('#photos .open')) on?.focus({ preventScroll: true })
  })
  const all = $derived(photos.length > 0 && photos.every((p) => selected.has(p.id)))

  function about(p: Photo) {
    const n = (p.versions ?? []).filter((v) => !v.details).length
    return `${p.name}, ${n ? plural(n, 'version') : 'no versions yet'}${p.pickedId ? ', best picked' : ''}`
  }
  function toggle(id: string) {
    const next = new Set(selected)
    if (!next.delete(id)) next.add(id)
    onselect(next)
  }
</script>

<aside id="photos" data-file-drop-target aria-label="Photos">
  {#if photos.length}
    <label class="all num" title="Select all photos for the next run"><input type="checkbox" checked={all} indeterminate={!all && selected.size > 0} onchange={() => onselect(all ? new Set() : new Set(photos.map((p) => p.id)))} />
      <span><span class="sr">Selected: </span>{selected.size}/{photos.length}</span></label>
  {/if}
  <!-- With one selected photo, it is always the open one, so the boxes would only be noise. -->
  <ul bind:this={list} class={{ picking: selected.size > 1 }}>
    {#each photos as p (p.id)}
      <li>
        <button class={['open', { on: p.id === current }]} onclick={() => onopen(p.id)} aria-current={p.id === current} aria-label={about(p)} title="{about(p)}&#10;{p.folder}">
          <img src={imageUrl(p, 320)} alt="" loading="lazy" draggable="false" />
          {#if p.pickedId}<span class="dot"></span>{/if}
        </button>
        <input type="checkbox" checked={selected.has(p.id)} onchange={() => toggle(p.id)} aria-label="Select {p.name}" />
        <button class="off" onclick={() => onremove([p.id])} aria-label="Take {p.name} off the list" title="Take off the list. The file stays on the disk">×</button>
      </li>
    {/each}
  </ul>
  <button class="add" popovertarget="list-menu" aria-label="Add photos and clear the list" title="Add photos and clear the list">
    <svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><path d="M9 2v14M2 9h14" /></svg>
  </button>
  <div class="menu" id="list-menu" popover ontoggle={() => (sure = false)}>
    <button popovertarget="list-menu" onclick={() => onadd(false)}>Add photos</button>
    <button popovertarget="list-menu" onclick={() => onadd(true)}>Add a folder</button>
    {#if photos.length}
      <button popovertarget="list-menu" disabled={!selected.size} onclick={() => onremove([...selected])}>Take {plural(selected.size, 'selected photo')} off the list</button>
      <!-- The first click only asks. -->
      {#if sure}<button popovertarget="list-menu" onclick={onclear}><strong>Really clear all {photos.length}?</strong></button>
      {:else}<button onclick={() => (sure = true)}>Clear the list</button>{/if}
      <p class="small quiet">Your files always stay on the disk.</p>
    {/if}
  </div>
</aside>

<style>
  aside { display: flex; flex-direction: column; align-items: center; gap: 10px; min-height: 0; padding: 20px 0; }
  .all { display: flex; gap: 6px; align-items: center; min-height: 40px; font-size: 14px; font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 6px 0; width: 100%; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; align-items: center; gap: 14px; scrollbar-width: thin; scrollbar-gutter: stable both-edges; }
  li { position: relative; flex: none; }
  .open { scroll-margin: 8px; position: relative; display: block; width: 64px; height: 64px; min-height: 0; padding: 0; border: 0; border-radius: 12px; }
  .open.on { outline: 3px solid var(--ink); outline-offset: 3px; }
  img { display: block; width: 100%; height: 100%; object-fit: cover; border-radius: 12px; }
  .dot { position: absolute; right: 5px; bottom: 5px; width: 12px; height: 12px; border-radius: 50%; background: var(--pencil); border: 2px solid #fff; }
  li input { position: absolute; left: 4px; top: 4px; box-shadow: 0 0 0 2px #fff; border-radius: 3px; opacity: 0; }
  .off { position: absolute; right: 2px; top: 2px; min-height: 0; width: 24px; height: 24px; padding: 0; border-radius: 50%; line-height: 1; opacity: 0; }
  .picking input, li:hover input, li:hover .off, li input:focus-visible, .off:focus-visible { opacity: 1; }
  .add { flex: none; display: grid; place-items: center; width: 64px; height: 64px; padding: 0; border-radius: 12px; anchor-name: --add; }
  .add path { stroke: currentColor; stroke-width: 2; stroke-linecap: round; }
  #list-menu { position-anchor: --add; left: calc(anchor(right) + 8px); top: anchor(top); margin: 0; position-try-fallbacks: --up; }
  @position-try --up { top: auto; bottom: anchor(bottom); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  :global(#photos.file-drop-target-active) { outline: 3px solid var(--ink); outline-offset: -3px; }
</style>

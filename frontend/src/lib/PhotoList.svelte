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
  }
  let { photos, current, selected, onopen, onselect, onadd, onremove }: Props = $props()
  const all = $derived(photos.length > 0 && photos.every((p) => selected.has(p.id)))

  const count = (p: Photo) => (p.versions ?? []).filter((v) => !v.details).length

  function toggle(id: string) {
    const next = new Set(selected)
    if (!next.delete(id)) next.add(id)
    onselect(next)
  }
</script>

<aside id="photos" data-file-drop-target>
  <h1>PicMend</h1>
  {#if photos.length}
    <div class="all">
      <label><input type="checkbox" checked={all} indeterminate={!all && selected.size > 0} onchange={() => onselect(all ? new Set() : new Set(photos.map((p) => p.id)))} />
        {selected.size} of {photos.length} selected</label>
      {#if selected.size}<button class="plain small" onclick={() => onremove([...selected])}>Take off list</button>{/if}
    </div>
    <ul>
      {#each photos as p (p.id)}
        <li class={{ on: p.id === current }}>
          <input type="checkbox" checked={selected.has(p.id)} onchange={() => toggle(p.id)} aria-label="Select {p.name}" />
          <button class="open" onclick={() => onopen(p.id)} aria-current={p.id === current} title="{p.folder}\{p.name}">
            <img class="print" src={imageUrl(p, 320)} alt="" loading="lazy" draggable="false" />
            <span class="text"><span class="file"><span class="head">{p.name.slice(0, -11)}</span><span>{p.name.slice(-11)}</span></span>
              <span class="small">{count(p) ? plural(count(p), 'version') : 'No versions yet'}{p.pickedId ? ', best picked' : ''}</span></span>
          </button>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="empty">Drop photos or a folder here.</p>
  {/if}
  <div class="add">
    <button onclick={() => onadd(false)}>Add photos</button>
    <button onclick={() => onadd(true)}>Add folder</button>
  </div>
</aside>

<style>
  aside { background: var(--side); color: #fff; display: flex; flex-direction: column; min-height: 0; }
  aside :focus-visible { outline-color: #fff; }
  h1 { font-size: 24px; font-weight: 700; line-height: 1; letter-spacing: -.02em; margin: 0; padding: 22px 18px 14px; }
  .all { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; padding: 0 18px 8px; min-height: 36px; font-size: 14px; }
  .all label { display: flex; gap: 8px; align-items: center; }
  ul { list-style: none; margin: 0; padding: 6px 18px 18px; overflow-y: auto; flex: 1; display: flex; flex-direction: column; gap: 16px; scrollbar-width: thin; scrollbar-color: #b4b4b4 transparent; }
  li { position: relative; flex: none; }
  li input { position: absolute; left: 10px; top: 10px; z-index: 1; box-shadow: 0 0 0 2px #fff; border-radius: 3px; }
  .open { display: grid; gap: 7px; width: 100%; border: 0; border-radius: 0; background: none; text-align: left; padding: 0; font-weight: 500; }
  .open:hover:not(:disabled) { background: none; }
  img { max-width: 132px; max-height: 120px; min-width: 60px; min-height: 40px; object-fit: contain; }
  .on img { max-width: 100%; max-height: 150px; border-width: 6px; box-shadow: var(--lifted); }
  .text { display: grid; min-width: 0; line-height: 1.3; }
  .file { display: flex; white-space: pre; min-width: 0; }
  .head { overflow: hidden; text-overflow: ellipsis; }
  .on .file { font-weight: 700; }
  .empty { padding: 6px 18px; flex: 1; }
  .add { display: grid; gap: 8px; padding: 12px 18px 18px; }
  .add button { min-height: 42px; border: 1.5px dashed #fff; border-radius: 6px; background: none; color: #fff; }
  .add button:hover { background: rgb(0 0 0 / .18); }
  :global(#photos.file-drop-target-active) { outline: 3px solid #fff; outline-offset: -3px; }
</style>

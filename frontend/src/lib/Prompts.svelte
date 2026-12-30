<script lang="ts">
  import { untrack } from 'svelte'
  import * as api from './api'
  import type { AppState, Mode, Scene } from './types'

  interface Props { app: AppState; mode: Mode; sceneId: string; note: string; onclose: () => void }
  let { app, mode, sceneId, note, onclose }: Props = $props()

  // The form starts with the saved texts and is not changed by later updates.
  const start = untrack(() => ({ rules: app.rules, scenes: app.scenes, id: mode === 'colorize' ? 'colorize' : sceneId }))
  let list = $state<Scene[]>([...start.rules, ...start.scenes].map((s) => ({ ...s })))
  let currentId = $state(start.id)
  let problem = $state('')
  let added = 0

  const current = $derived(list.find((s) => s.id === currentId) ?? list[0])
  const isRule = (s: Scene) => s.id === 'restore' || s.id === 'colorize'
  const groups = $derived([
    { title: 'Restore', list: list.filter((s) => s.id === 'restore') },
    { title: 'Kinds of photos', list: list.filter((s) => !isRule(s)) },
    { title: 'Colorize', list: list.filter((s) => s.id === 'colorize') },
  ])
  const changed = (s: Scene) => !s.custom && s.text.trim() !== s.original
  /** The rules with the text of a kind of photo, as the AI gets them. */
  const complete = $derived.by(() => {
    if (current.id === 'colorize') return current.text + (note.trim() ? `\n\nKnown facts about this photo, use these colors: ${note.trim()}` : '')
    const kind = isRule(current) ? (list.find((s) => s.id === start.id && !isRule(s)) ?? list.find((s) => !isRule(s))!) : current
    return list.find((s) => s.id === 'restore')!.text.replaceAll('{kind}', () => kind.text.trim()) + (note.trim() ? `\n\nAbout this photo: ${note.trim()}` : '')
  })
  const before = JSON.stringify([...start.rules, ...start.scenes])
  const dirty = $derived(JSON.stringify(list) !== before)

  const open = (el: HTMLDialogElement) => { el.showModal(); el.focus() }
  function add() {
    const id = `new-${++added}`
    list.push({ id, label: '', hint: '', text: '', custom: true })
    currentId = id
  }
  function remove(id: string) {
    list = list.filter((s) => s.id !== id)
    currentId = list.find((s) => !isRule(s))!.id
  }
  async function save(e: SubmitEvent) {
    e.preventDefault()
    problem = ''
    try {
      await api.settings({
        prompts: Object.fromEntries(list.filter((s) => !s.custom).map((s) => [s.id, s.text])),
        scenes: $state.snapshot(list).filter((s) => s.custom),
      })
      onclose()
    } catch (err) { problem = (err as Error).message }
  }
</script>

<dialog tabindex="-1" {@attach open} {onclose} aria-labelledby="prompts-title"
  oncancel={(e) => { if (dirty && !problem) { e.preventDefault(); problem = 'Your changes are not saved yet. Press Esc again to discard them.' } }}>
  <form onsubmit={save}>
    <h2 id="prompts-title">Prompts</h2>
    <div class="body">
      <nav aria-label="Prompts">
        {#each groups as g (g.title)}
          <h3>{g.title}</h3>
          {#each g.list as s (s.id)}
            <button type="button" class="item" aria-current={s.id === current.id} onclick={() => (currentId = s.id)}>{s.label || 'New kind'}{#if changed(s)}<span class="small">Changed</span>{/if}</button>
          {/each}
          {#if g.title === 'Kinds of photos'}<button type="button" class="plain" onclick={add}>Add your own</button>{/if}
        {/each}
      </nav>
      <div class="edit">
        {#if current.custom}
          <label class="field"><span>Name</span><input type="text" bind:value={current.label} /></label>
        {:else}
          <h3>{current.label}</h3>
        {/if}
        <p class="small quiet">{current.custom ? 'Says what should change. The rules for restoring are always added.' : current.hint}</p>
        <textarea aria-label="Text of the prompt" spellcheck="false" bind:value={current.text} placeholder="Remove the green tint…"></textarea>
        {#if current.custom}
          <button type="button" class="line" onclick={() => remove(current.id)}>Remove this kind</button>
        {:else}
          <button type="button" class="line" disabled={!changed(current)} onclick={() => (current.text = current.original ?? current.text)}>Reset to original</button>
        {/if}
        <details>
          <summary>Show the complete prompt the AI gets</summary>
          <p class="complete small">{complete}</p>
        </details>
      </div>
    </div>
    <div class="foot">
      <p class={{ problem }} role="status">{problem || 'A changed prompt makes new pictures, so photos you already restored would cost again.'}</p>
      <button type="button" class="line" onclick={onclose}>Cancel</button>
      <button class="main">Save prompts</button>
    </div>
  </form>
</dialog>

<style>
  dialog { border: 0; border-radius: 20px; padding: 0; width: min(980px, 94vw); height: min(720px, 90vh); max-height: none; background: var(--panel); color: var(--ink); box-shadow: 0 20px 60px rgb(0 0 0 / .45); }
  dialog::backdrop { background: rgb(60 60 60 / .6); }
  form { display: flex; flex-direction: column; height: 100%; }
  h2 { padding: 22px 26px 12px; font-size: 26px; letter-spacing: -.02em; }
  .body { flex: 1; min-height: 0; display: grid; grid-template-columns: 230px minmax(0, 1fr); gap: 26px; padding: 0 26px 18px; }
  nav { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; overflow-y: auto; margin: 0 -4px; padding: 0 4px 4px; }
  nav h3 { font-size: 13px; color: var(--soft); margin: 14px 0 4px; }
  nav h3:first-child { margin-top: 0; }
  .item { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; flex: none; border-radius: 8px; padding: 4px 10px; margin-left: 0; background: none; text-align: left; font-weight: 500; }
  .item:hover:not(:disabled) { background: #e6e6e6; box-shadow: none; }
  .item[aria-current='true'], .item[aria-current='true']:hover:not(:disabled) { background: var(--ink); color: #fff; }
  .edit { display: flex; flex-direction: column; align-items: flex-start; gap: 9px; min-height: 0; overflow-y: auto; padding: 2px; }
  .field { display: grid; gap: 4px; width: 100%; }
  .field span { font-weight: 600; }
  textarea { flex: 1 0 200px; resize: none; line-height: 1.5; }
  details { width: 100%; }
  summary { cursor: pointer; }
  .complete { white-space: pre-wrap; user-select: text; background: var(--sheet); border-radius: 8px; padding: 12px 14px; margin-top: 8px; }
  .foot { display: flex; align-items: center; gap: 10px; padding: 14px 26px; border-top: 1px solid var(--line); }
  .foot p { margin-right: auto; }
  .problem { font-weight: 600; }
  .foot button { flex: none; min-height: 42px; font-size: 15px; }
</style>

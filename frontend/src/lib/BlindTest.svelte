<script module lang="ts">
  import type { Photo, Version } from './types'
  export interface Pair { photo: Photo; version: Version }
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { imageUrl } from './api'
  import { rank, twice, winners, type Answer } from './blind'
  import { plural } from './format'
  import Stage from './Stage.svelte'
  import type { View } from './types'

  interface Props {
    pairs: Pair[]
    onpick: (pairs: Pair[]) => Promise<void>
    onclose: () => void
  }
  let { pairs, onpick, onclose }: Props = $props()

  const words = ['Worse than the scan', 'Poor', 'Fine', 'Good', 'Perfect']
  let order = $state.raw<Pair[]>([])
  let answers = $state.raw<Answer<Pair>[]>([])
  let shown = $state.raw<Pair | null>(null)
  let ready = $state(false)
  let broken = $state(0)
  let finished = $state(false)
  let picked = $state('')
  let view = $state.raw<View>({ zoom: 1, x: 0.5, y: 0.5 })
  let spot = $state.raw<{ x: number; y: number } | null>(null)

  const photos = $derived(new Set(order.map((p) => p.photo.id)).size)
  const nameOf = (p: Pair) => p.version.label + (p.version.details ? ', original details' : '')
  // With several photos the versions are compared by model, so v1 and v2 count together.
  const modelOf = (p: Pair) => p.version.label.replace(/ [vc]\d+\b/g, '') + (p.version.kind === 'colorized' ? ', colorized' : '') + (p.version.details ? ', original details' : '')
  const ranking = $derived(rank(answers, photos > 1 ? modelOf : nameOf))
  const best = $derived(winners(answers, (p) => p.photo.id, (p) => p.version.id))
  const repeats = $derived.by(() => {
    const twoOf = rank(answers, (p) => p.version.id).map((r) => r.scores).filter((s) => s.length === 2)
    return { all: twoOf.length, same: twoOf.filter(([a, b]) => Math.abs(a - b) <= 1).length }
  })

  async function open(url: string) {
    const img = new Image()
    img.src = url
    await img.decode()
  }

  /** Shows the next pair. Answers are possible only when both pictures are really there. */
  async function next() {
    ready = false
    const at = answers.length, pair = order[at]
    if (!pair) { finished = true; return }
    try {
      await Promise.all([open(imageUrl(pair.photo)), open(imageUrl(pair.version))])
    } catch {
      if (finished) return
      broken++
      answers = answers.filter((a) => a.item !== pair)
      order = order.filter((p) => p !== pair)
      return next()
    }
    if (finished) return
    if (shown?.photo.id !== pair.photo.id) view = { zoom: 1, x: 0.5, y: 0.5 }
    shown = pair
    ready = true
  }
  function begin() {
    order = twice(untrack(() => pairs))
    answers = []; broken = 0; finished = false; picked = ''; shown = null
    void next()
  }
  function rate(score: number) {
    if (!ready || !shown) return
    answers = [...answers, { item: shown, score }]
    void next()
  }
  function back() {
    if (!ready || !answers.length) return
    answers = answers.slice(0, -1)
    void next()
  }
  function stop() {
    if (finished || !answers.length) { finished = true; onclose() } else finished = true
  }
  async function pick() {
    await onpick(best.found)
    picked = best.found.length === 1 ? 'Picked as best.' : `Picked for ${plural(best.found.length, 'photo')}.`
  }
  function key(e: KeyboardEvent) {
    if (e.repeat || e.ctrlKey || e.altKey || e.metaKey) return
    if (e.key === 'Escape') { e.preventDefault(); stop() }
    else if (finished) return
    else if (e.key >= '1' && e.key <= '5') { e.preventDefault(); rate(Number(e.key)) }
    else if (e.key === 'Backspace') { e.preventDefault(); back() }
  }
  onMount(begin)
</script>

<svelte:window onkeydown={key} />

<div class="blind" role="dialog" aria-modal="true" aria-labelledby="blind-title">
  <header>
    <h2 id="blind-title">Blind test</h2>
    {#if !finished}<p class="num" aria-live="polite">{Math.min(answers.length + 1, order.length)} of {order.length}</p>{/if}
    <div class="right">
      {#if !finished}<button onclick={back} disabled={!answers.length || !ready}>Back <kbd>⌫</kbd></button>{/if}
      <button onclick={stop}>{finished ? 'Close' : answers.length ? 'Stop and show the result' : 'Close'} <kbd>Esc</kbd></button>
    </div>
  </header>
  {#if finished}
    <div class="result sheet">
      <h2>{ranking.length < 2 ? 'Too few answers to compare' : `${ranking[0].name}${ranking[1].average === ranking[0].average ? ' and others share first place' : ' is your favorite'}`}</h2>
      {#if ranking.length}
        <table>
          <thead><tr><th>Version</th><th>{photos > 1 ? 'Answers' : 'Your answers'}</th><th>Average</th></tr></thead>
          <tbody>
            {#each ranking as r (r.name)}
              <tr>
                <th scope="row">{#if photos === 1}<img src={imageUrl(r.item.version, 320)} alt="" />{/if}{r.name}</th>
                <td>{photos > 1 ? r.scores.length : r.scores.join(' and ')}</td>
                <td class="num">{r.average.toFixed(1)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if repeats.all}<p>You saw {plural(repeats.all, 'picture')} twice. For {repeats.same} of them your two answers were the same or one step apart.{repeats.same * 2 < repeats.all ? ' That is not much, so the order above is not reliable.' : ''}</p>{/if}
        {#if best.ties}<p>{photos === 1 ? 'There is a tie, so nothing can be picked automatically.' : `${plural(best.ties, 'photo')} with a tie will not be changed.`}</p>{/if}
      {/if}
      {#if broken}<p>{plural(broken, 'picture')} could not be opened and was left out.</p>{/if}
      <div class="actions">
        {#if picked}<p class="done" role="status">{picked}</p>
        {:else if best.found.length && ranking.length > 1}<button class="main" onclick={pick}>{photos === 1 ? 'Pick the winner as best' : 'Pick the winner of each photo as best'}</button>{/if}
        <button onclick={begin}>Test again</button>
      </div>
    </div>
  {:else if shown}
    <div class="photo">
      {#key shown}
        <Stage photo={shown.photo} left={null} right={{ ...shown.version, label: 'New version' }} all={[]} compare="side" bind:view bind:spot onselect={() => {}} />
      {/key}
    </div>
    <div class="ask">
      <p>How good is the new version?</p>
      <div class="answers">
        {#each words as word, i (word)}
          <button disabled={!ready} onclick={(e) => { e.currentTarget.blur(); rate(i + 1) }}><kbd>{i + 1}</kbd> {word}</button>
        {/each}
      </div>
      <p class="small">Every version appears twice, in random order. Wheel to zoom, drag to move, hold Space for the original.</p>
    </div>
  {:else}
    <p class="wait">Opening the pictures…</p>
  {/if}
</div>

<style>
  .blind { position: fixed; inset: 0; z-index: 10; background: var(--ground); display: flex; flex-direction: column; }
  header { display: flex; align-items: center; gap: 16px; padding: 14px 24px 12px; }
  .photo { flex: 1; min-height: 0; display: flex; padding: 0 28px; }
  .right { display: flex; gap: 8px; margin-left: auto; }
  kbd { font: inherit; font-size: 13px; font-weight: 500; opacity: .7; }
  .ask { display: grid; justify-items: center; gap: 10px; padding: 14px 24px 18px; text-align: center; }
  .ask p:first-child { font-size: 20px; font-weight: 700; letter-spacing: -.01em; }
  .answers { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; }
  .answers button { min-height: 44px; border-radius: 22px; padding: 4px 18px; }
  .answers kbd { margin-right: 5px; }
  .wait { margin: auto; }
  .result { margin: auto; width: min(640px, 92vw); max-height: calc(100% - 90px); overflow-y: auto; background: var(--sheet); border-radius: 20px; padding: 28px 32px; display: grid; gap: 16px; }
  .result h2 { font-size: 26px; letter-spacing: -.02em; }
  table { border-collapse: collapse; width: 100%; text-align: left; }
  thead th { font-size: 13px; font-weight: 500; color: var(--soft); padding: 0 0 6px; }
  tbody th, td { padding: 8px 12px 8px 0; border-top: 1px solid var(--line); font-weight: 500; }
  tbody th { font-weight: 600; }
  tr > :last-child { text-align: right; padding-right: 0; }
  td.num { font-size: 20px; font-weight: 700; }
  tbody img { display: inline-block; vertical-align: middle; width: 64px; height: 64px; object-fit: cover; border-radius: 10px; margin-right: 14px; }
  .actions { display: flex; align-items: center; gap: 12px; }
  .actions button:not(.main) { background: var(--sheet); border-color: var(--edge); }
  .done { font-weight: 600; }
</style>

<script lang="ts">
  import * as api from './api'
  import { duration, usd } from './format'
  import type { Run } from './types'

  interface Props { run: Run; onopen: (photoId: string) => void; onclose: () => void; onerror: (text: string) => void }
  let { run, onopen, onclose, onerror }: Props = $props()
  let stopping = $state(false)

  const words = { queued: 'Waiting', running: '', done: 'Done', failed: 'Failed', skipped: 'Skipped', stopped: 'Stopped' }
  const finished = $derived(run.jobs.filter((j) => j.status !== 'queued' && j.status !== 'running').length)

  async function stop() {
    stopping = true
    try { await api.stop() } catch (e) { onerror((e as Error).message) }
  }
</script>

<div class="progress">
  <h2>{run.active ? `${finished} of ${run.jobs.length} finished` : 'Run finished'}</h2>
  <div class="bar big" role="progressbar" aria-label="Whole run" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(run.progress * 100)}><i style:width="{run.progress * 100}%"></i></div>
  <p class="num total">
    {run.active ? `About ${duration(run.secondsLeft)} left, ${usd(run.costUsd)} so far` : `${usd(run.costUsd)} in total`}
  </p>
  <ul>
    {#each run.jobs as j (j.id)}
      <li>
        <button class="job" onclick={() => onopen(j.photoId)}>
          <span class="row"><span class="model">{j.model}</span>
            <span class="num">{j.status === 'running' ? `${Math.round(j.progress * 100)} %` : words[j.status]}{j.status === 'done' ? `, ${duration(j.seconds)}` : ''}</span></span>
          <span class="quiet small file">{j.photo}</span>
          {#if j.status === 'running'}<span class="bar"><i style:width="{j.progress * 100}%"></i></span>{/if}
        </button>
        {#if j.error}<p class="small problem">{j.error}</p>{/if}
        {#if j.notes}<p class="small quiet">{j.notes}</p>{/if}
      </li>
    {/each}
  </ul>
  <div class="foot">
    {#if run.active}<button class="line" disabled={stopping} onclick={stop}>{stopping ? 'Stopping' : 'Stop the run'}</button>
      <span class="quiet small">Pictures that are already running may still be charged.</span>
    {:else}<button class="main" onclick={onclose}>Set up a new run</button>{/if}
  </div>
</div>

<style>
  .progress { display: flex; flex-direction: column; min-height: 100%; padding: 20px 22px 0; }
  h2 { font-size: 26px; letter-spacing: -.02em; }
  .bar { display: block; height: 5px; border-radius: 6px; overflow: hidden; background: var(--line); }
  .bar.big { height: 12px; margin: 14px 0 8px; }
  i { display: block; height: 100%; background: var(--ink); transition: width .35s linear; }
  .total { font-size: 16px; margin-bottom: 14px; }
  ul { list-style: none; margin: 0; padding: 0 0 14px; }
  li { border-top: 1px solid var(--line); padding: 9px 0; }
  .job { display: grid; width: 100%; gap: 1px; border: 0; border-radius: 4px; background: none; padding: 0; text-align: left; font-weight: 400; }
  .job:hover:not(:disabled) { background: none; }
  .row { display: flex; justify-content: space-between; gap: 8px; }
  .model { font-weight: 600; }
  .file { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .job .bar { margin-top: 5px; }
  .problem { background: #e4e4e4; border-radius: 8px; padding: 8px 11px; margin-top: 6px; user-select: text; }
  .foot { position: sticky; bottom: 0; margin: auto -22px 0; padding: 14px 22px 18px; background: var(--panel); border-top: 1px solid var(--line); display: grid; gap: 8px; }
</style>

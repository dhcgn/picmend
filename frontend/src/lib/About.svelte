<script lang="ts">
  import * as api from './api'
  import type { AppState } from './types'

  let { app, onclose }: { app: AppState; onclose: () => void } = $props()
  const open = (el: HTMLDialogElement) => { el.showModal(); el.focus() }
  let dialog = $state<HTMLDialogElement>()
  let problem = $state('')

  const build = $derived(app.build)
  const update = $derived(app.update)
  const busy = $derived(['checking', 'downloading', 'restarting'].includes(update.state))
  const status = $derived(({
    '': 'This build cannot update itself. Only released versions from GitHub can.',
    idle: '',
    checking: 'Looking for a new version…',
    current: 'This is the newest version.',
    available: `PicMend ${update.version} is available.`,
    downloading: `Downloading PicMend ${update.version}, ${Math.round(update.progress * 100)} %`,
    ready: `PicMend ${update.version} is downloaded.`,
    restarting: 'PicMend is restarting…',
    failed: update.error,
  })[update.state])

  async function act(f: () => Promise<unknown>) {
    problem = ''
    try { await f() } catch (e) { problem = (e as Error).message }
  }
</script>

<dialog tabindex="-1" bind:this={dialog} {@attach open} {onclose} aria-labelledby="about-title">
  <h2 id="about-title">PicMend</h2>
  <dl>
    <dt>Version</dt><dd>{build.version}</dd>
    <dt>Commit</dt><dd title={build.commit}>{build.commit ? build.commit.slice(0, 7) : 'Unknown'}{build.changed ? ', with later changes' : ''}</dd>
    <dt>Built</dt><dd>{build.date ? new Date(build.date).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' }) : 'Unknown'}</dd>
  </dl>
  <p role="status">{status}</p>
  {#if update.version && update.notes}<p class="notes small">{update.notes}</p>{/if}
  {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
  {#if update.state}
    <label class="small"><input type="checkbox" checked={app.settings.checkUpdates} onchange={(e) => act(() => api.settings({ checkUpdates: e.currentTarget.checked }))} />
      Ask GitHub for a new version when PicMend starts</label>
  {/if}
  <div class="foot">
    <button class="line" onclick={() => dialog?.close()}>Close</button>
    {#if update.version}<button class="main" disabled={busy || app.run?.active} title={app.run?.active ? 'Possible when the run is finished' : undefined} onclick={() => act(() => api.update(true))}>{update.state === 'ready' ? 'Restart now' : 'Update and restart'}</button>
    {:else if update.state}<button class="main" disabled={busy} onclick={() => act(() => api.update(false))}>Check for updates</button>{/if}
  </div>
</dialog>

<style>
  dialog { border: 0; border-radius: 20px; padding: 26px 30px; width: min(480px, 92vw); max-height: 88vh; background: var(--panel); color: var(--ink); box-shadow: 0 20px 60px rgb(0 0 0 / .35); }
  dialog::backdrop { background: rgb(60 60 60 / .6); }
  h2 { font-size: 26px; letter-spacing: -.02em; }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 6px 20px; margin: 14px 0 18px; }
  dd { margin: 0; font-weight: 600; user-select: text; }
  .notes { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; max-height: 30vh; overflow-y: auto; margin-top: 10px; padding: 12px 16px; border-radius: 12px; background: var(--sheet); }
  .problem { margin-top: 10px; font-weight: 600; }
  label { display: flex; align-items: center; gap: 8px; margin-top: 14px; cursor: pointer; }
  .foot { display: flex; justify-content: flex-end; gap: 10px; margin-top: 20px; }
  .foot button { min-height: 42px; font-size: 15px; }
</style>

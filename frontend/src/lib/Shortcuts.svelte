<script lang="ts">
  let { rows, onclose }: { rows: { show?: string; text?: string }[]; onclose: () => void } = $props()
  const open = (el: HTMLDialogElement) => { el.showModal(); el.focus() }
  let dialog = $state<HTMLDialogElement>()
</script>

<dialog tabindex="-1" bind:this={dialog} {@attach open} {onclose} aria-labelledby="keys-title">
  <h2 id="keys-title">Keyboard shortcuts</h2>
  <dl>
    {#each rows.filter((r) => r.show) as r (r.show)}
      <div><dt>{#each r.show!.split(' ') as k (k)}<kbd>{k}</kbd>{/each}</dt><dd>{r.text}</dd></div>
    {/each}
  </dl>
  <p class="small quiet">Tab reaches everything else, Enter presses it. The blind test shows its own keys.</p>
  <button class="line close" onclick={() => dialog?.close()}>Close</button>
</dialog>

<style>
  dialog { border: 0; border-radius: 20px; padding: 26px 30px; width: min(820px, 94vw); max-height: 92vh; background: var(--panel); color: var(--ink); box-shadow: 0 20px 60px rgb(0 0 0 / .35); }
  dialog::backdrop { background: rgb(60 60 60 / .6); }
  h2 { font-size: 26px; letter-spacing: -.02em; }
  dl { columns: 2 320px; column-gap: 36px; margin: 16px 0; }
  dl div { display: flex; align-items: center; gap: 14px; min-height: 38px; break-inside: avoid; }
  dt { flex: 0 0 132px; display: flex; gap: 5px; }
  dd { margin: 0; line-height: 1.25; }
  .close { margin-top: 14px; }
  kbd { font: inherit; font-size: 13px; font-weight: 600; min-width: 28px; padding: 3px 8px; border-radius: 7px; background: var(--sheet); box-shadow: 0 0 0 1px var(--line); text-align: center; white-space: nowrap; }
</style>

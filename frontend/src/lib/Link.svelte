<script lang="ts">
  import { openPage } from './api'

  let { href, text }: { href: string; text: string } = $props()
  /** In the user's own browser, where the user is signed in. */
  function go(e: MouseEvent) {
    e.preventDefault()
    openPage(href).catch(() => window.open(href, '_blank', 'noopener'))
  }
</script>

<a {href} title={href} onclick={go}>{text}</a>

<style>
  a { color: inherit; font-weight: 500; text-underline-offset: 3px; }
  a:hover { text-decoration-thickness: 2px; }
</style>

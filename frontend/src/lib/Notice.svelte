<script lang="ts">
  import Link from './Link.svelte'
</script>

<div class="notice small">
  <h3>Your photos leave this computer</h3>
  <p>Every run sends the photos, the prompt and your note to Replicate or OpenAI. Replicate can pass them on to the company behind the model. Only send photos if you trust these companies with them, above all photos of people.</p>
  <p>Your photos must also be allowed by their terms: <Link href="https://replicate.com/terms" text="Replicate terms" />, <Link href="https://openai.com/policies/usage-policies/" text="OpenAI usage policies" />. You are responsible for what you send.</p>
</div>

<style>
  .notice { display: grid; gap: 6px; padding: 13px 16px; border-radius: 12px; background: var(--sheet); }
</style>

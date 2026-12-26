<script lang="ts">
  // Right above a form's button: what it does, in the words of what stands in the form. It keeps its height, so the
  // button keeps its place.
  import type { Snippet } from "svelte";
  let { missing = "", children }: { /** What it cannot do without, once they pressed. */ missing?: string; children: Snippet } = $props();
</script>

{#if missing}<p role="alert" class="miss">{missing}</p>{:else}<p aria-live="polite">{@render children()}</p>{/if}

<style>
  p {
    flex: 0 0 100%;
    min-height: 2.9em;
    margin-bottom: 4px;
    line-height: 1.45;
  }
  .miss {
    color: var(--bad-ink);
  }
</style>

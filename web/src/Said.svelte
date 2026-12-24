<script lang="ts">
  // An answer among the steps in the talk: read it, change it, send it.
  import type { Proposal } from "@cell/app";
  import Letter from "./Letter.svelte";
  let { input, change, done }: { p: Proposal; input: Record<string, any>; change: (x: Record<string, any>) => void; done?: boolean } = $props();
  const request = $derived(Number(input.request ?? input.requests?.[0] ?? 0));
</script>

{#if request}<Letter {request} text={String(input.text ?? "")} topics={input.topics ?? []} still={done} change={(text) => change({ text })} />
{:else}<p class="plain">{input.text}</p>{/if}

<style>
  .plain {
    white-space: pre-wrap;
    line-height: 1.5;
  }
</style>

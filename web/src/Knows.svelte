<script lang="ts">
  // What we know about it, while somebody is still on the phone: a sentence for each thing they ask, with where it is
  // from. Where they tell of danger, what they have to hear first stands above it.
  import Icon from "@cell/ui/Icon.svelte";
  import { api, said } from "./api.ts";
  let { text }: { text: string } = $props();
  type Found = Awaited<ReturnType<typeof api.findTopics>>["topics"];
  let found = $state.raw<Found>([]), before = $state("");
  $effect(() => {
    const q = text.trim();
    if (q.length < 4) return void ((found = []), (before = ""));
    let on = true;
    const w = setTimeout(() => void api.findTopics({ text: q, limit: 3 }).then((x) => on && ((found = x.topics), (before = x.sayFirst ?? "")), () => {}), 300);
    return () => ((on = false), clearTimeout(w));
  });
</script>

<div role="status">
  {#if before}<p class="before"><Icon name="warn" size={16} /><span>{before}</span></p>{/if}
  {#each found as x (x.topic + x.says)}<p><b>{x.title}</b> {said(x)}</p>{/each}
</div>

<style>
  div {
    display: grid;
    gap: 6px;
  }
  div:empty {
    display: none;
  }
  p {
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .before {
    display: flex;
    gap: 8px;
    font-weight: 600;
  }
  .before :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--warn);
  }
  b {
    font-weight: 600;
  }
</style>

<script lang="ts">
  // What we know about it, while somebody is still on the phone: the one sentence that says it, with where it is from.
  import { api, said } from "./api.ts";
  let { text }: { text: string } = $props();
  type Found = Awaited<ReturnType<typeof api.findTopics>>["topics"];
  let found = $state.raw<Found>([]);
  $effect(() => {
    const q = text.trim();
    if (q.length < 4) return void (found = []);
    let on = true;
    const w = setTimeout(() => void api.findTopics({ text: q }).then((x) => on && (found = x.topics), () => {}), 300);
    return () => ((on = false), clearTimeout(w));
  });
</script>

<div role="status">
  {#each found as x (x.topic)}<p><b>{x.title}</b> {said(x)}</p>{/each}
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
  b {
    font-weight: 600;
  }
</style>

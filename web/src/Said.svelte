<script lang="ts">
  // An answer among the steps in the talk: read it, change it, see where it goes, send it.
  import type { Proposal } from "@cell/app";
  import { t } from "@cell/app";
  import { untrack } from "svelte";
  import { api, type Checked } from "./api.ts";
  import Goes from "./Goes.svelte";
  import Letter from "./Letter.svelte";
  let { input, change, done }: { p: Proposal; input: Record<string, any>; change: (x: Record<string, any>) => void; done?: boolean } = $props();
  const all = $derived<number[]>(input.requests ?? []), request = $derived(Number(input.request ?? all[0] ?? 0)), many = $derived(!input.request);
  const more = $derived({ to: input.to, files: input.files, private: input.private });
  let check = $state.raw<Checked>();
  untrack(() => {
    if (!many && !done) void api.checkAnswer({ request, text: String(input.text ?? ""), topics: input.topics ?? [], ...more }).then((c) => (check ??= c), () => {});
  });
</script>

{#if request}
  <Letter {request} text={String(input.text ?? "")} topics={input.topics ?? []} {more} {check} still={done} change={(text) => change({ text })} seen={(c) => (check = c)}>{#if !many}<Goes {check} />{/if}</Letter>
{:else}<p class="plain">{input.text}</p>{/if}
{#if many}<p class="small t2">{t("Geht an ", "Goes to ")}{#if all.length}{#each all.slice(0, 12) as id, i (id)}{i ? ", " : ""}<a class="lk" href="/requests/{id}">{id}</a>{/each}{all.length > 12 ? t(` und ${all.length - 12} weitere`, ` and ${all.length - 12} more`) : ""}{:else if input.topic}<a class="lk" href="/topics/{input.topic}">{t("alle, die zu diesem Thema warten", "everyone who waits on this topic")}</a>{/if}.</p>{/if}

<style>
  .plain {
    white-space: pre-wrap;
    line-height: 1.5;
  }
</style>

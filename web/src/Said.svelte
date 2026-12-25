<script lang="ts">
  // An answer among the steps in the talk: what the customer wrote, the answer to read or change, where it goes.
  import type { Proposal } from "@cell/app";
  import { t } from "@cell/app";
  import { untrack } from "svelte";
  import { api, type Checked, type Whole } from "./api.ts";
  import Goes from "./Goes.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Letter from "./Letter.svelte";
  import Quote from "./Quote.svelte";
  import To from "./To.svelte";
  let { input, change, done }: { p: Proposal; input: Record<string, any>; change: (x: Record<string, any>) => void; done?: boolean } = $props();
  const all = $derived<number[]>(input.requests ?? []), request = $derived(Number(input.request ?? all[0] ?? 0)), many = $derived(!input.request);
  const more = $derived({ to: input.to, files: input.files, private: input.private, vows: input.vows });
  let check = $state.raw<Checked>(), whole = $state.raw<Whole>();
  const asked = $derived(whole?.messages.findLast((m) => m.dir === "in"));
  untrack(() => {
    if (!many) void api.getRequest({ request }).then((w) => (whole = w), () => {});
    if (!many && !done) void api.checkAnswer({ request, text: String(input.text ?? ""), topics: input.topics ?? [], ...more }).then((c) => (check ??= c), () => {});
  });
</script>

{#if whole && asked}<blockquote><p class="small t2">{t(`Das schrieb ${whole.request.name}:`, `${whole.request.name} wrote:`)}</p><Quote text={asked.text} ours={asked.ours} lang={whole.request.lang} cut={300} /></blockquote>{/if}
{#if input.before && !done}<p class="besides"><Icon name="eye" size={16} /><span><b>{t("Sieh vorher nach:", "Look at this first:")}</b> {input.before}</span></p>{/if}
{#if input.besides && !done}<p class="besides"><Icon name="todo" size={16} /><span><b>{t("Außerdem zu tun:", "Also to do:")}</b> {input.besides}</span></p>{/if}
{#if request}
  <Letter {request} text={String(input.text ?? "")} topics={input.topics ?? []} {more} {check} still={done} change={(text) => change({ text })} seen={(c) => (check = c)}>{#snippet head()}{#if !many}<To {check} />{/if}{/snippet}{#if !many}<Goes {check} />{/if}</Letter>
{:else}<p class="plain">{input.text}</p>{/if}
{#if many}<p class="small t2">{t("Geht an ", "Goes to ")}{#if all.length}{#each all.slice(0, 12) as id, i (id)}{i ? ", " : ""}<a class="lk" href="/requests/{id}">{id}</a>{/each}{all.length > 12 ? t(` und ${all.length - 12} weitere`, ` and ${all.length - 12} more`) : ""}{:else if input.topic}<a class="lk" href="/topics/{input.topic}">{t("alle, die zu diesem Thema warten", "everyone who waits on this topic")}</a>{/if}.</p>{/if}

<style>
  blockquote {
    display: grid;
    gap: 4px;
    padding-left: 14px;
    margin: 0;
    border-left: 2px solid var(--hl3);
    color: var(--t2);
    line-height: 1.5;
  }
  .besides {
    display: flex;
    gap: 10px;
    line-height: 1.5;
  }
  .besides :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .plain {
    white-space: pre-wrap;
    line-height: 1.5;
  }
</style>

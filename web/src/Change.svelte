<script lang="ts">
  // What a topic would say from now on: what is new in it stands out, and
  // what goes is struck through.
  import { t } from "@cell/app";
  import type { Topic } from "./api.ts";
  import Still from "./Still.svelte";
  let { input, topic }: { input: Record<string, any>; topic?: Pick<Topic, "id" | "tell" | "how"> } = $props();
  // "1. Januar" ends no sentence.
  const parts = (s: string) => s.match(/[^\n]+?(?:(?:[!?]|\.(?!(?<=\b\d\d?\.)\s(?:Jan|Feb|Mär|Apr|Mai|Jun|Jul|Aug|Sep|Okt|Nov|Dez)))(?=\s|$)|$)/gm)?.map((x) => x.trim()).filter(Boolean) ?? [];
  const both = $derived(
    [
      { name: t("Das sage ich Kunden künftig:", "This is what I tell customers from now on:"), to: input.tell, was: topic?.tell },
      { name: t("So machen wir es künftig (sehen Kunden nie):", "How we do it from now on (customers never see this):"), to: input.how, was: topic?.how },
    ].flatMap(({ name, to, was }) => {
      if (typeof to !== "string" || to.trim() === (was ?? "").trim()) return [];
      const old = new Set(parts(was ?? "")), now = parts(to);
      const some = now.some((x) => old.has(x));
      return [{ name, to, now: some ? now.map((x) => ({ x, fresh: !old.has(x) })) : [], goes: some ? [...old].filter((x) => !now.includes(x)) : [] }];
    }),
  );
</script>

{#each both as b (b.name)}
  <div class="n">
    <p class="small t2">{b.name}</p>
    <p class="w">{#each b.now as { x, fresh }, i (i)}{#if fresh}<mark>{x}</mark>{:else}{x}{/if}{" "}{:else}{b.to}{/each}</p>
    {#if b.goes.length}<p class="small t2 off">{t("Das fällt weg:", "This goes:")}</p><p class="w t2"><s>{b.goes.join(" ")}</s></p>{/if}
  </div>
{:else}
  {#if topic?.tell}<div class="n"><p class="small t2">{t("Das sage ich Kunden dazu:", "This is what I tell customers about it:")}</p><p class="w">{topic.tell}</p></div>{/if}
{/each}
{#if topic && typeof input.tell === "string" && input.also?.length}<Still topic={topic.id} tell={input.tell} fixed={input.also} />{/if}

<style>
  .n {
    display: grid;
    gap: 2px;
  }
  .n + :global(.n) {
    margin-top: 12px;
  }
  .off {
    margin-top: 10px;
  }
  .w {
    overflow-wrap: anywhere;
    white-space: pre-wrap;
    line-height: 1.55;
  }
  mark {
    margin: 0 -1px;
    padding: 1px 3px;
    border-radius: 5px;
    background: color-mix(in oklch, var(--ok) 20%, transparent);
    color: inherit;
    font-weight: 550;
    box-decoration-break: clone;
    -webkit-box-decoration-break: clone;
  }
</style>

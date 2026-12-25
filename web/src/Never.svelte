<script lang="ts">
  // What always waits for a person, whatever a topic allows: the fixed kinds, and the company's own words (S-95).
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "./api.ts";

  type House = Awaited<ReturnType<typeof api.getHouse>>;
  let { house: h, again }: { house: House; again: () => unknown } = $props();
  let word = $state("");
  const doing = new Doing();
  const save = (never: string[], did: string) => doing.do(async () => (await api.changeHouse({ never }), tell(did, { undo: true }), (word = ""), await again()), true);
  const add = () => word.trim() && void save([...h.never, word.trim()], t(`Gut. Geht es um „${word.trim()}“, siehst du es immer zuerst.`, `Good. When it is about “${word.trim()}”, you always see it first.`));
  const drop = (w: string) => save(h.never.filter((x) => x !== w), t(`„${w}“ halte ich nicht mehr zurück.`, `I no longer hold back “${w}”.`));
</script>

<section class="card form" id="never">
  <h2 class="ct"><Icon name="shield" />{t("Was ich nie allein tue", "What I never do alone")}</h2>
  <p class="t2">{t("Das kommt immer erst zu euch, auch bei Themen, die ich allein beantworten darf:", "This always comes to you first, also on topics I may answer alone:")}</p>
  <ul>{#each h.always as x (x)}<li>{x}</li>{/each}</ul>
  <div class="own">
    <p class="b1" id="never-own">{t("Und immer, wenn es um das hier geht", "And whenever it is about this")}</p>
    <p class="small t2">{t("Steht eins dieser Wörter in der Frage oder in meiner Antwort, liest sie erst jemand von euch. „Rabatt“ gilt auch für „Mengenrabatte“.", "When one of these words stands in the question or in my answer, one of you reads it first. “Discount” also counts for “discounts”.")}</p>
    {#if h.never.length}<ul class="words" aria-labelledby="never-own">{#each h.never as w (w)}<li class="tag">{w}<button aria-label={t(`„${w}“ wegnehmen`, `Take away “${w}”`)} disabled={doing.now} onclick={() => drop(w)}><Icon name="x" size={12} /></button></li>{/each}</ul>{/if}
    <form onsubmit={(e) => (e.preventDefault(), add())}><input class="in" bind:value={word} maxlength="60" autocomplete="off" aria-labelledby="never-own" placeholder={t("Zum Beispiel Rabatt", "Such as discount")} /><button class="b l" disabled={!word.trim() || doing.now}>{t("Dazunehmen", "Add it")}</button></form>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
</section>

<style>
  .form,
  .own {
    display: grid;
    gap: 14px;
    align-content: start;
  }
  .own {
    gap: 8px;
    padding-top: 14px;
    border-top: 1px solid var(--hl);
    line-height: 1.45;
  }
  .ct {
    margin-bottom: 0;
  }
  .b1 {
    font-weight: 600;
  }
  .small {
    max-width: 72ch;
  }
  ul:not(.words) {
    columns: 2 320px;
    column-gap: 32px;
    line-height: 1.45;
  }
  ul:not(.words) li {
    position: relative;
    padding: 3px 0 3px 16px;
    break-inside: avoid;
  }
  ul:not(.words) li::before {
    content: "";
    position: absolute;
    top: 0.9em;
    left: 2px;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--mute);
  }
  .words {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .tag {
    height: 32px;
    padding-right: 4px;
    font-size: var(--t-sm);
  }
  .tag button {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: inherit;
  }
  .tag button:hover {
    background: var(--tint2);
  }
  form {
    display: flex;
    gap: 8px;
    max-width: 520px;
  }
  form .in,
  form .b {
    height: 44px;
  }
</style>

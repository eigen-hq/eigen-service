<script lang="ts">
  // How a call went: they were spoken to, with what was agreed in a sentence, or nobody answered.
  import { asFault, Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { first, type Request } from "./api.ts";
  import { rang } from "./ring.ts";

  let { r, missed = false, done, cancel }: { r: Request; /** Nobody has said yet whether they answered. */ missed?: boolean; done: (reached: boolean) => void; cancel: () => void } = $props();
  let text = $state("");
  const doing = new Doing();
  const note = (reached: boolean, write = false) => doing.do(async () => {
      const says = await rang(r, reached, text, write);
      done(reached);
      says();
    }, true);
</script>

<form onsubmit={(e) => (e.preventDefault(), void note(true))}>
  <input class="in" bind:value={text} autocomplete="off" placeholder={t("Was ist abgemacht? Zum Beispiel: Bringt es Dienstag um 9. (freiwillig)", "What was agreed? Such as: Brings it on Tuesday at 9. (optional)")} aria-label={t("Was ist abgemacht?", "What was agreed?")} onkeydown={(e) => e.key === "Escape" && (cancel(), e.stopPropagation())} {@attach (n: HTMLInputElement) => n.focus({ preventScroll: true })} />
  <div>
    <button class="b p l" disabled={doing.now}>{t("Festhalten", "Note it")}</button>
    {#if r.email || r.channel === "page"}<button type="button" class="b l" disabled={doing.now} onclick={() => note(true, true)}>{t("Und kurz schriftlich bestätigen", "And confirm it in writing")}</button>{/if}
    {#if missed}<button type="button" class="b l" disabled={doing.now} onclick={() => note(false)}>{t("Nicht erreicht", "No answer")}</button>{/if}
    <button type="button" class="b q l" onclick={cancel}>{t("Doch nicht", "Never mind")}</button>
  </div>
</form>
{#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
  }
  .in {
    min-height: 44px;
  }
  div {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>

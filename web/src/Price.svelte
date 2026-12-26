<script lang="ts">
  // A price in an answer no longer holds: the new one goes in right here, and with one press
  // it stands wherever the old one stood, in this answer, too.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { untrack } from "svelte";
  import { api, type Fact, type OldPrices } from "./api.ts";
  import Still from "./Still.svelte";

  let { fact, topic, now = "", done }: { fact: Fact; topic: number; /** The one they wrote into the answer themselves. */ now?: string; /** It is kept: how it reads in the answer. stays: the old one also holds, for something else. */ done: (now: string, stays: boolean) => void } = $props();
  let typed = $state(untrack(() => now)), here = $state.raw<OldPrices["here"]>(), also = $state<number[]>([]), still = $state<Still>();
  const doing = new Doing();
  const fresh = $derived((now || typed).trim());
  const figure = /\d[\d.,]*\d|\d/;
  const one = $derived(/^\D*(?:\d[\d.,]*\d|\d)\D*$/.test(fresh) && fresh.match(figure)![0] !== fact.text.match(figure)![0]);
  $effect(() => {
    if (!one) here = undefined;
  });
  const keep = () =>
    doing.do(async () => {
      if (!one || (await still?.unseen()) || !here) return;
      await api.changeTopic({ topic, tell: here.tell, released: here.released, also });
      tell(t("Gemerkt.", "Kept in mind."), { undo: true });
      done(fact.text.replace(figure, fresh.match(figure)![0]), here.stays ?? false);
    }, true);
</script>

<form class="p small" onsubmit={(e) => (e.preventDefault(), void keep())}>
  {#if now}<p>{t(`Kostet das jetzt für alle ${now} statt ${fact.text}?`, `Is it ${now} instead of ${fact.text} for everyone now?`)}</p>
  {:else}<label><span>{t("Neuer Preis", "New price")}</span><input class="in" inputmode="decimal" autocomplete="off" bind:value={typed} /></label>{/if}
  {#if one}
    <Still bind:this={still} {topic} swap={{ old: fact.text, new: fresh, says: fact.quote }} bind:here bind:also />
    {#if here}<div><button class="b" disabled={doing.now}>{also.length ? (also.length === 1 ? t("An beiden Stellen merken", "Keep it in both places") : t(`An allen ${also.length + 1} Stellen merken`, `Keep it in all ${also.length + 1} places`)) : t("Merken", "Keep it")}</button></div>{/if}
  {/if}
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
</form>

<style>
  .p {
    display: grid;
    gap: 10px;
    padding: 12px 18px 16px;
    border-top: 1px solid var(--hl);
  }
  label {
    display: flex;
    align-items: center;
    gap: 12px;
    color: var(--t2);
    font-weight: 500;
    white-space: nowrap;
  }
  .p .in {
    width: 9rem;
  }
  @media (max-width: 720px) {
    .p {
      padding-inline: 14px;
    }
  }
</style>

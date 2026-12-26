<script lang="ts">
  // The price that goes stands in other topics, too: each place, with the new one in,
  // so that one press changes them all.
  import { t } from "@cell/app";
  import { SvelteMap } from "svelte/reactivity";
  import { api, type OldPrices } from "./api.ts";
  type Swap = { old: string; new: string; /** The sentence it stands in. */ says?: string };
  let { topic, tell = "", swap, here = $bindable(), also = $bindable([]), fixed }: { topic: number; /** Its new text. */ tell?: string; /** In place of it: one price for another. */ swap?: Swap; /** The topic itself with it. */ here?: OldPrices["here"]; /** The topics that change along. */ also?: number[]; /** On a card that says already which. */ fixed?: number[] } = $props();
  const asked = $derived(JSON.stringify(swap ? { topic, ...swap } : { topic, tell }));
  let found = $state.raw<OldPrices["still"]>([]);
  const chosen = new SvelteMap<number, boolean>();
  const list = $derived(fixed ? found.filter((x) => fixed.includes(x.topic)) : found);
  const on = (x: OldPrices["still"][number]) => chosen.get(x.topic) ?? x.same;
  let looked = ""; // what was looked up last
  const look = async (now: string) => {
    const x = await api.oldPrices(JSON.parse(now)).catch(() => undefined);
    if (x && now === asked) (looked = now), (found = x.still), (here = x.here);
  };
  $effect(() => {
    const now = asked, w = setTimeout(() => void look(now), fixed ? 0 : 300);
    return () => clearTimeout(w);
  });
  /** The hand was faster than the look: there are places nobody has seen yet. */
  export async function unseen() {
    if (looked === asked) return false;
    const had = found.length;
    await look(asked);
    return found.length > had;
  }
  $effect(() => {
    if (!fixed) also = list.filter(on).map((x) => x.topic);
  });
  /** Word for word, as only figures differ. */
  const words = (x: { says: string; would: string }) => {
    const to = x.would.split(" ");
    return x.says.split(" ").map((was, i) => ({ was, to: to[i] ?? was }));
  };
</script>

{#snippet line(x: { title: string; says: string; would: string })}<span><b>{x.title}</b> {#each words(x) as w, i (i)}{#if w.was === w.to}{w.to}{:else}<s class="t2">{w.was}</s> <mark>{w.to}</mark>{/if}{" "}{/each}</span>{/snippet}

<div aria-live="polite">
  {#if here}<div class="still small"><p>{@render line(here)}</p></div>{/if}
  {#if list.length}
    <div class="still small">
      <p class="t2">{fixed ? t("Das ändert sich dann auch:", "This changes then, too:") : list.length === 1 ? t("Hier steht der alte Preis auch noch:", "The old price still stands here, too:") : t("An diesen Stellen steht der alte Preis auch noch:", "The old price still stands in these places, too:")}</p>
      {#each list as x (x.topic)}
        {#if fixed}<p>{@render line(x)}</p>
        {:else}<label><input type="checkbox" checked={on(x)} onchange={(e) => chosen.set(x.topic, e.currentTarget.checked)} />{@render line(x)}</label>{/if}
      {/each}
      {#if !fixed && list.some((x) => !on(x))}<p class="t2">{t("Wo kein Haken ist, bleibt der Preis, wie er ist.", "Where there is no tick, the price stays as it is.")}</p>{/if}
    </div>
  {/if}
</div>

<style>
  .still {
    display: grid;
    gap: 6px;
    margin-top: 12px;
    line-height: 1.5;
  }
  label {
    display: flex;
    gap: 10px;
    min-height: 32px;
    padding: 6px 0;
    cursor: pointer;
  }
  input {
    flex: none;
    width: 18px;
    height: 18px;
    margin: 1px 0 0;
    accent-color: var(--ink);
  }
  span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  b {
    display: block;
    font-weight: 600;
  }
  mark {
    padding: 1px 3px;
    border-radius: 5px;
    background: color-mix(in oklch, var(--ok) 20%, transparent);
    color: inherit;
    font-weight: 550;
  }
</style>

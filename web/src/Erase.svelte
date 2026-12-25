<script lang="ts">
  // Everything about a customer goes, after one look at it, and they hear it from us first (S-96).
  import { call, Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Forgetting from "@cell/app/Forgetting.svelte";
  import { copyOf } from "@cell/app/person";
  import Sheet from "@cell/app/Sheet.svelte";
  import Parting from "./Parting.svelte";

  let { customer, name, onclose, ongone }: { customer: number; name: string; onclose: () => void; ongone: () => void } = $props();
  const ref = $derived(`customer/${customer}`);
  let input = $state.raw<{ keep?: string[]; tell?: boolean }>({}), seen = $state(false), took = $state(false), parting = $state<ReturnType<typeof Parting>>();
  const doing = new Doing(), copying = new Doing();
  const copy = () => copying.do(async () => (await copyOf(ref), (took = true)));
  const erase = () =>
    doing.do(async () => {
      await parting!.before(() => call("forgetPerson", { ref, ...input }));
      onclose();
      ongone();
      tell(t("Gelöscht, für immer.", "Deleted, for good."));
    }, true);
</script>

<Sheet title={t(`Daten von ${name} löschen?`, `Delete the data of ${name}?`)} {onclose}>
  <Forgetting {ref} {input} change={(x) => (input = { ...input, ...x })} onlook={(l) => (seen || (input = { ...input, tell: !!l.mail && !!l.letter }), (seen = true))} />
  <Parting {customer} bind:this={parting} />
  {#if seen}
    <div class="copy">
      <span>{t("Vorher eine Kopie?", "A copy first?")}<small class="mute">{took ? t("Sie liegt bei deinen Downloads. Sieh sie durch, bevor du sie weitergibst: Auch andere können darin vorkommen.", "It is in your downloads. Look through it before you hand it on: others may be named in it, too.") : t(`Alles über ${first(name)} in einer Datei, zum Weitergeben.`, `Everything about ${first(name)} in one file, to hand over.`)}</small></span>
      <button class="b" disabled={copying.now} onclick={copy}>{copying.now ? t("Kommt gleich …", "On its way …") : t("Herunterladen", "Download")}</button>
    </div>
  {/if}
  {#if doing.fault ?? copying.fault}<div class="broke"><Fault fault={(doing.fault ?? copying.fault)!} small /></div>{/if}
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !seen} onclick={erase}>{t("Für immer löschen", "Delete for good")}</button>
    <button class="b l" onclick={onclose}>{t("Nichts löschen", "Delete nothing")}</button>
  {/snippet}
</Sheet>

<style>
  .copy {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 16px;
    margin-top: var(--s5);
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .copy span {
    flex: 1 1 240px;
    min-width: 0;
  }
  .copy .b {
    flex: none;
  }
  small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-sm);
    text-wrap: pretty;
  }
  .broke {
    margin-top: var(--s4);
  }
</style>

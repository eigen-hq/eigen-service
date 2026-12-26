<script lang="ts">
  // What customers should know for a while, in a sentence, and until when.
  import { Doing, t, tell, wrong } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { untrack } from "svelte";
  import { api, type Notice } from "./api.ts";
  import Spell from "./Spell.svelte";

  let { n, again, onclose }: { /** One that holds already. */ n?: Partial<Notice>; again?: () => Promise<unknown>; onclose: () => void } = $props();
  let text = $state(untrack(() => n?.text ?? "")), starts = $state(untrack(() => n?.starts ?? "")), ends = $state(untrack(() => n?.ends ?? ""));
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const { id } = await api.changeNotice({ notice: n?.id, text: text.trim(), starts: starts || undefined, ends: ends || undefined });
      onclose();
      // It reaches customers, so nothing takes it back unseen: a new one is ended again.
      const back = async () => (await api.endNotice({ notice: id }), tell(t("Gilt nicht mehr.", "It no longer holds.")), await again?.());
      tell(t("Gut, das sage ich allen, die es angeht.", "Good, I tell everyone it matters to."), n?.id ? {} : { button: { label: t("Doch nicht", "Never mind"), press: () => void back().catch(wrong) } });
      await again?.();
    }, true);
</script>

<Sheet title={n?.id ? t("Hinweis ändern", "Change the notice") : t("Was sollen Kunden gerade wissen?", "What should customers know right now?")} {onclose}>
  <form id="notice" class="form" onsubmit={(e) => (e.preventDefault(), void save())}>
    <!-- svelte-ignore a11y_autofocus -->
    <label class="field"><span>{t("So lesen es Kunden", "As customers read it")}</span><textarea autofocus bind:value={text} placeholder={t("Vom 24. Dezember bis 2. Januar haben wir zu. Bestellungen gehen ab dem 3. Januar raus.", "We are closed from 24 December to 2 January. Orders leave from 3 January on.")}></textarea></label>
    <div class="fix"><Spell {text} change={(x) => (text = x)} /></div>
    <div class="two">
      <label class="field"><span>{t("Ab (leer: sofort)", "From (empty: now)")}</span><input type="date" bind:value={starts} /></label>
      <label class="field"><span>{t("Bis einschließlich", "Until and including")}</span><input type="date" bind:value={ends} min={starts} /></label>
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form="notice" disabled={!text.trim() || doing.now}>{t("So sagen", "Tell them")}</button><button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    gap: 16px;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
    gap: 12px;
  }
  .fix {
    margin-top: -8px;
  }
  .fix:empty {
    display: none;
  }
</style>

<script lang="ts">
  // What customers should know for a while, in a sentence. The days are in it: the fields below take them from there.
  import { Doing, lang, Said, t, tell, wrong } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Mark from "@cell/app/Mark.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { untrack } from "svelte";
  import { api, type Notice } from "./api.ts";
  import Spell from "./Spell.svelte";
  import Then from "./Then.svelte";

  let { n, again, onclose }: { /** One that holds already. */ n?: Partial<Notice>; again?: () => Promise<unknown>; onclose: () => void } = $props();
  const f = $state(untrack(() => ({ starts: n?.starts ?? "", ends: n?.ends ?? "" })));
  const said = untrack(() => new Said(f, (x) => api.readForm({ form: "notice", ...x }), { fresh: !n?.id }));
  untrack(() => n?.text && said.say(n.text));
  let asked = $state(false);
  const today = new Date().toLocaleDateString("sv");
  const day = (iso: string) => new Date(`${iso}T12:00`).toLocaleDateString(lang, { day: "numeric", month: "long" });
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!said.words.trim()) return void ((asked = true), form.querySelector("textarea")?.focus());
      if (!(await said.ready(form))) return;
      // Where nothing but today was assumed, the sentence itself is asked once more: it says when a day in it cannot be read.
      const open = !!said.why("starts") && !f.ends;
      const { id } = await api.changeNotice({ notice: n?.id, text: said.words.trim(), starts: (!open && f.starts) || undefined, ends: f.ends || undefined });
      onclose();
      // It reaches customers, so nothing takes it back unseen: a new one is ended again.
      const back = async () => (await api.endNotice({ notice: id }), tell(t("Gilt nicht mehr.", "It no longer holds.")), await again?.());
      tell(t("Gut, das sage ich allen, die es angeht.", "Good, I tell everyone it matters to."), n?.id ? {} : { button: { label: t("Doch nicht", "Never mind"), press: () => void back().catch(wrong) } });
      await again?.();
    }, true);
</script>

<Sheet title={n?.id ? t("Hinweis ändern", "Change the notice") : t("Was sollen Kunden gerade wissen?", "What should customers know right now?")} {onclose}>
  <form id="notice" class="form" novalidate onsubmit={(e) => (e.preventDefault(), void save(e.currentTarget))}>
    <Say {said} label={t("So lesen es Kunden", "As customers read it")} hint={t("Vom 24. Dezember bis 2. Januar haben wir zu. Bestellungen gehen ab dem 3. Januar raus.", "We are closed from 24 December to 2 January. Orders leave from 3 January on.")} />
    <div class="fields">
      <label class="field"><span>{t("Ab", "From")}<Mark {said} of="starts" /></span><input type="date" required bind:value={f.starts} /></label>
      <label class="field"><span>{t("Bis einschließlich", "Until and including")}</span><input type="date" bind:value={f.ends} min={f.starts} /></label>
    </div>
    <div class="more"><Spell text={said.words} change={(x) => said.say(x)} /></div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <Then missing={asked && !said.words.trim() ? t("Ein Satz genügt.", "One sentence is enough.") : ""}>
      {t("Kunden lesen das auf eurer Seite und in meinen Antworten.", "Customers read it on your page and in my answers.")}
      {#if f.ends && f.ends === f.starts}{t(`Es gilt am ${day(f.starts)}.`, `It holds on ${day(f.starts)}.`)}
      {:else if f.starts > today}{f.ends ? t(`Es gilt vom ${day(f.starts)} bis ${day(f.ends)}.`, `It holds from ${day(f.starts)} to ${day(f.ends)}.`) : t(`Es gilt ab ${day(f.starts)}, bis ihr es beendet.`, `It holds from ${day(f.starts)} until you end it.`)}
      {:else}{f.ends ? t(`Es gilt ab sofort bis ${day(f.ends)}.`, `It holds from now to ${day(f.ends)}.`) : t("Es gilt ab sofort, bis ihr es beendet.", "It holds from now until you end it.")}{/if}
    </Then>
    <button class="b p l" form="notice" disabled={doing.now}>{t("So sagen", "Tell them")}</button><button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    gap: 14px;
  }
  /* What customers read is read here as a whole. */
  .form :global(.say textarea) {
    height: 112px;
  }
  /* What may come while they type has its room, so the button below stays where it is. */
  .more {
    display: grid;
    place-content: start;
    min-height: 32px;
  }
</style>

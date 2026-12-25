<script lang="ts">
  // Before the page for customers opens: whose it is has to stand on it, and what the law wants there is said
  // while it is still closed (S-25).
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "./api.ts";

  type House = Awaited<ReturnType<typeof api.getHouse>>;
  let { house: h, again, onclose }: { house: House; again: () => unknown; onclose: () => void } = $props();
  // What is missing when this opens stays on the screen, also once it is filled in.
  // svelte-ignore state_referenced_locally
  const asks = { name: !h.name, imprint: !h.imprint, privacy: !h.privacy };
  let name = $state(""), imprint = $state(""), privacy = $state(""), looked = $state(false);
  const doing = new Doing();
  const lacks = $derived((asks.imprint && !imprint.trim()) || (asks.privacy && !privacy.trim()));
  const look = () =>
    doing.do(async () => {
      const x = await api.readWebsite({ url: h.website });
      imprint ||= x.imprint ?? "";
      privacy ||= x.privacy ?? "";
      looked = true;
      await again();
    }, true);
  const open = () =>
    doing.do(async () => {
      await api.changeHouse({ page: true, ...(asks.name && { name: name.trim() }), ...(imprint.trim() && { imprint: imprint.trim() }), ...(privacy.trim() && { privacy: privacy.trim() }) });
      tell(t("Die Seite ist offen.", "The page is open."), { undo: true });
      await again();
      onclose();
    }, true);
  /** The keyboard goes along into it, and back to where one came from. */
  const along = (form: HTMLElement) => {
    const was = document.activeElement as HTMLElement | null, around = form.parentElement;
    form.querySelector<HTMLElement>("input, button")?.focus();
    return () => setTimeout(() => document.activeElement === document.body && (was?.isConnected && was !== document.body ? was : around?.querySelector<HTMLElement>("button"))?.focus());
  };
</script>

<form class="open" {@attach along} onsubmit={(e) => (e.preventDefault(), void open())}>
  {#if asks.name}<label class="field"><span>{t("Wie heißt ihr? So steht es oben auf der Seite.", "What are you called? It stands at the top of the page.")}</span><input bind:value={name} autocomplete="organization" maxlength="120" /></label>{/if}
  {#if asks.imprint || asks.privacy}
    <p class="t2">{asks.imprint && asks.privacy ? t("Impressum und Datenschutzerklärung fehlen noch. Auf eine Seite für Kunden gehören beide, meist stehen sie schon auf eurer Website.", "The imprint and the privacy notice are still missing. A page for customers needs both, and mostly they already stand on your website.") : asks.imprint ? t("Das Impressum fehlt noch. Auf eine Seite für Kunden gehört es dazu.", "The imprint is still missing. A page for customers needs one.") : t("Die Datenschutzerklärung fehlt noch. Auf eine Seite für Kunden gehört sie dazu.", "The privacy notice is still missing. A page for customers needs one.")}</p>
    {#if h.website && !looked}<div><button type="button" class="b" disabled={doing.now} onclick={look}>{t("Auf eurer Website nachsehen", "Look on your website")}</button></div>{/if}
    {#if looked && lacks}<p class="small t2">{t("Auf der ersten Seite eurer Website steht kein Link dorthin. Trag ihn hier ein.", "The first page of your website has no link to it. Put it in here.")}</p>{/if}
    <div class="two">
      {#if asks.imprint}<label class="field"><span>{t("Euer Impressum", "Your imprint")}</span><input bind:value={imprint} inputmode="url" placeholder="example.com/imprint" /></label>{/if}
      {#if asks.privacy}<label class="field"><span>{t("Eure Datenschutzerklärung", "Your privacy notice")}</span><input bind:value={privacy} inputmode="url" placeholder="example.com/privacy" /></label>{/if}
    </div>
  {/if}
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  <div class="acts"><button class="b p l" disabled={doing.now || (asks.name && !name.trim())}>{lacks ? t("Vorerst ohne öffnen", "Open without it for now") : t("Seite öffnen", "Open the page")}</button><button type="button" class="b l" onclick={onclose}>{t("Zu lassen", "Leave it closed")}</button></div>
</form>

<style>
  .open {
    display: grid;
    gap: 14px;
  }
  .t2 {
    max-width: 72ch;
    line-height: 1.5;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
    gap: 14px;
  }
</style>

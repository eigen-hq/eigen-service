<script lang="ts">
  // Someone called, or stood in the shop: who, and what about. The rest goes on like with any other request.
  import { Doing, go, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "./api.ts";
  import Whom, { type Known } from "./Whom.svelte";

  let { onclose }: { onclose: () => void } = $props();
  let who = $state(""), to = $state.raw<Known>(), text = $state(""), email = $state(""), phone = $state("");
  let field = $state<HTMLTextAreaElement>();
  const ready = $derived(!!text.trim() && (!!to || !!(who.trim() || email.trim() || phone.trim())));
  const doing = new Doing();
  const note = () =>
    doing.do(async () => {
      const r = await api.createRequest({ text: text.trim(), channel: "phone", ...(to ? { customer: to.id } : { name: who.trim(), email: email.trim(), phone: phone.trim() }) });
      onclose();
      tell(t("Notiert. Ich schreibe eine Antwort.", "Noted. I am writing an answer."));
      go(`/requests/${r.id}`);
    }, true);
</script>

<Sheet title={t("Wer hat angerufen?", "Who called?")} {onclose}>
  <form id="call" class="form" onsubmit={(e) => (e.preventDefault(), ready && void note())}>
    <Whom bind:to bind:whom={who} label={t("Name", "Name")} picked={() => field?.focus()} away={onclose} belongs={{ ask: t("Ging es darum?", "Was it about that?"), go: t("Dann sag es mir dort", "Then tell me there") }} />
    <label class="field"><span>{t("Worum geht es?", "What is it about?")}</span><textarea bind:this={field} bind:value={text} onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && ready && (e.preventDefault(), void note())} placeholder={t("Braucht ihr Rad bis Freitag zurück und fragt, was die Reparatur kostet", "Needs her bike back by Friday and asks what the repair costs")}></textarea></label>
    {#if !to}<div class="two">
      <label class="field"><span>{t("E-Mail, dann schreibe ich die Antwort", "Email, then I write the answer")}</span><input type="email" bind:value={email} autocomplete="off" /></label>
      <label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={phone} autocomplete="off" /></label>
    </div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form="call" disabled={!ready || doing.now}>{t("Notieren", "Note it")}</button><button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(200px, 100%), 1fr));
    align-items: end;
    gap: 16px;
  }
</style>

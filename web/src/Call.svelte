<script lang="ts">
  // Someone called, or stood in the shop: who, and what about. The rest goes on like with any other request.
  import { Doing, go, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "./api.ts";
  import { unsent } from "./kept.ts";
  import Knows from "./Knows.svelte";
  import Whom, { type Known } from "./Whom.svelte";

  let { onclose }: { onclose: () => void } = $props();
  // Closed by accident or for a customer at the counter: opened again, it stands there as one left it.
  type Half = { who: string; to?: Known; text: string; email: string; phone: string };
  const was = unsent.get<Half>("call");
  let who = $state(was?.who ?? ""), to = $state.raw(was?.to), text = $state(was?.text ?? ""), email = $state(was?.email ?? ""), phone = $state(was?.phone ?? "");
  const some = $derived(!!(to || who.trim() || text.trim() || email.trim() || phone.trim()));
  let done = false;
  $effect(() => {
    const now: Half = { who, to, text, email, phone };
    if (!done) some ? unsent.put("call", now) : unsent.drop("call");
  });
  const end = () => ((done = true), unsent.drop("call"), onclose());
  let field = $state<HTMLTextAreaElement>();
  const ready = $derived(!!text.trim() && (!!to || !!(who.trim() || email.trim() || phone.trim())));
  const doing = new Doing();
  const note = () =>
    doing.do(async () => {
      const r = await api.createRequest({ text: text.trim(), channel: "phone", ...(to ? { customer: to.id } : { name: who.trim(), email: email.trim(), phone: phone.trim() }) });
      end();
      tell(t("Notiert. Ich schreibe eine Antwort.", "Noted. I am writing an answer."));
      go(`/requests/${r.id}`);
    }, true);
</script>

<Sheet title={t("Wer hat angerufen?", "Who called?")} {onclose}>
  <form id="call" class="form" onsubmit={(e) => (e.preventDefault(), ready && void note())}>
    <Whom bind:to bind:whom={who} label={t("Name", "Name")} picked={() => field?.focus()} away={onclose} belongs={{ ask: t("Ging es darum?", "Was it about that?"), go: t("Dann sag es mir dort", "Then tell me there") }} />
    <label class="field"><span>{t("Worum geht es?", "What is it about?")}</span><textarea bind:this={field} bind:value={text} onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && ready && (e.preventDefault(), void note())} placeholder={t("Braucht ihr Rad bis Freitag zurück und fragt, was die Reparatur kostet", "Needs her bike back by Friday and asks what the repair costs")}></textarea></label>
    <Knows {text} />
    {#if !to}<div class="two">
      <label class="field"><span>{t("E-Mail, dann schreibe ich die Antwort", "Email, then I write the answer")}</span><input type="email" bind:value={email} autocomplete="off" /></label>
      <label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={phone} autocomplete="off" /></label>
    </div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form="call" disabled={!ready || doing.now}>{t("Notieren", "Note it")}</button>{#if some}<button class="b l" onclick={end}>{t("Verwerfen", "Drop it")}</button>{:else}<button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/if}{/snippet}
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

<script lang="ts">
  // Someone should hear something they did not ask about. One sentence says whom and what (S-119): the agent
  // writes the mail, and shows it before it leaves.
  import { Doing, go, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, them } from "./api.ts";
  import Belongs from "./Belongs.svelte";
  import { unsent } from "./kept.ts";
  import Then from "./Then.svelte";
  import Whom, { type Known } from "./Whom.svelte";

  let { onclose }: { onclose: () => void } = $props();
  type Form = { to?: Known; name: string; email: string };
  const f = $state<Form>({ to: undefined, name: "", email: "" });
  const said = new Said(f, (x) => api.readForm({ form: "message", ...x }));
  // As with a call: what one began stands there again.
  const was = unsent.get<Form & { words: string }>("begin");
  if (was) {
    const { words, ...h } = was;
    Object.assign(f, h);
    said.say(words);
  }
  const some = $derived(!!(said.words.trim() || f.to || f.name.trim() || f.email.trim()));
  let done = false, asked = $state(false);
  $effect(() => {
    const now = { ...$state.snapshot(f), words: said.words };
    if (!done) some ? unsent.put("begin", now) : unsent.drop("begin");
  });
  const end = () => ((done = true), unsent.drop("begin"), onclose());
  const email = $derived(f.to?.email || f.email.trim()), who = $derived(them(f.to?.name || f.name) || email);
  const missing = $derived(!asked ? "" : !said.words.trim() ? t("Was soll ich schreiben? Ein Satz genügt.", "What shall I write? One sentence is enough.") : !email ? t("Wohin? Eine Mailadresse fehlt noch.", "Where to? A mail address is still missing.") : "");
  const doing = new Doing();
  const write = (form: HTMLFormElement) =>
    doing.do(async () => {
      await said.done();
      asked = true;
      if (!said.words.trim()) return void form.querySelector("textarea")?.focus();
      if (!email) return void form.querySelector<HTMLInputElement>("[type=email]")?.focus();
      if (!form.reportValidity()) return;
      // Who else has that address is the same person.
      const to = f.to && (f.to.email ? f.to.id : (await api.changeAddress({ customer: f.to.id, email })).id);
      const r = await api.writeFirst({ ...(to ? { customer: to } : { email, name: f.name.trim() }), say: said.words.trim() });
      end();
      tell(t("Ich schreibe die Nachricht. Raus geht sie erst mit deinem Ja.", "I am writing the message. It leaves only with your yes."));
      go(`/requests/${r.id}`);
    }, true);
</script>

<Sheet title={t("Wem soll ich was schreiben?", "Whom shall I write to, and what?")} {onclose}>
  <form id="begin" class="form" novalidate onsubmit={(e) => (e.preventDefault(), void write(e.currentTarget))}>
    <Say {said} label={t("Wem soll ich was schreiben?", "Whom shall I write to, and what?")} hint={t("Sag Uwe Kolb, sein Rad ist fertig, abholen geht heute bis 18 Uhr, 89 Euro.", "Tell Uwe Kolb his bike is ready, to be picked up today until 6 pm, 89 euros.")} />
    <div class="fields">
      <Whom bind:to={f.to} bind:whom={f.name} {said} label={t("Name", "Name")} address={(a) => (f.email = a)} />
      <label class="field"><span>{t("Mailadresse", "Mail address")}</span>{#if f.to?.email}<input type="email" value={email} readonly />{:else}<input type="email" bind:value={f.email} autocomplete="off" aria-invalid={asked && !email} />{/if}</label>
    </div>
    <div class="more"><Belongs to={f.to} ask={t("Gehört es dazu?", "Does it belong to that?")} go={t("Dann dort schreiben", "Then write there")} away={(open) => (said.words.trim() && unsent.put(`note/${open}`, { text: said.words }), end())} /></div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <Then {missing}>
      {email ? t(`Ich schreibe die Mail an ${who} und lege sie dir vor. Raus geht sie erst mit deinem Ja.`, `I write the mail to ${who} and lay it before you. It leaves only with your yes.`) : t("Ich schreibe die Mail und lege sie dir vor. Raus geht sie erst mit deinem Ja.", "I write the mail and lay it before you. It leaves only with your yes.")}
    </Then>
    <button class="b p l" form="begin" disabled={doing.now}>{t("Schreib die Nachricht", "Write the message")}</button>{#if some}<button class="b l" onclick={end}>{t("Verwerfen", "Drop it")}</button>{:else}<button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/if}
  {/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  /* What may come while they type has its room, so the button below stays where it is. */
  .more {
    display: grid;
    align-content: start;
    gap: 8px;
    min-height: 44px;
  }
</style>

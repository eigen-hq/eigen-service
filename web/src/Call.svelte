<script lang="ts">
  // Someone called, or stood in the shop. One sentence says who and what about, who calls back and by when, and the
  // fields below fill from it (S-119). The rest goes on like with any other request.
  import { ahead, call, data, Doing, go, here, lastAct, local, more, onDay, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { api, first, them } from "./api.ts";
  import Belongs from "./Belongs.svelte";
  import { unsent } from "./kept.ts";
  import Knows from "./Knows.svelte";
  import Then from "./Then.svelte";
  import Whom, { settle, type Known, type Perhaps } from "./Whom.svelte";

  let { onclose }: { onclose: () => void } = $props();
  type Form = { to?: Known; /** A person said that it is them. */ same: boolean; name: string; email: string; phone: string; owner: string; due: string; urgent: boolean; /** The sentence asks for a call back; it says that all is said. */ calls: boolean; settled: boolean };
  const none: Form = { to: undefined, same: false, name: "", email: "", phone: "", owner: "", due: "", urgent: false, calls: false, settled: false };
  // Closed by accident or for a customer at the counter, it is kept. The next call begins empty all the same.
  type Half = Form & { words: string };
  const f = $state<Form>({ ...none });
  const said = new Said(f, (x) => api.readForm({ form: "call", ...x }));
  let at = $state(`call/${Date.now()}`);
  const others = $derived(unsent.all<Half>("call").filter(([k]) => k !== at));
  const some = $derived(!!(said.words.trim() || f.to || f.name.trim() || f.email.trim() || f.phone.trim()));
  let done = false;
  $effect(() => {
    const now = { ...$state.snapshot(f), words: said.words };
    if (!done) untrack(() => (some ? unsent.put(at, now) : unsent.drop(at)));
  });
  const end = () => ((done = true), unsent.drop(at), onclose());
  const goOn = (k: string, { words, ...h }: Half) => ((at = k), Object.assign(f, h), said.say(words));
  const line = (h: Half) => h.words.replace(/\s+/g, " ") || h.to?.name || h.name || h.phone || h.email;
  let asked = $state(false), dated = $state(false), perhaps = $state<Perhaps>();
  /** What they put in beside a name that stands there is theirs, unless there is an address already: one is one person's. */
  const sure = () => f.to && (f.same = !f.to.email);
  const people = data(() => call<{ people: { sub: string; name: string }[] }>("listPeople"), ["kit_person"]);
  const today = local(new Date().toISOString()).slice(0, 10), tomorrow = local(ahead(1, 12)).slice(0, 10);
  const phone = $derived(f.phone.trim() || f.to?.phone), email = $derived(f.email.trim() || f.to?.email);
  /** Nothing else is left to do for anyone. */
  const over = $derived(f.settled && !f.owner && !f.due && !f.urgent);
  const name = $derived(f.to?.name || f.name), who = $derived(name ? them(name) : t("den Menschen am Telefon", "whoever called"));
  const by = $derived(f.owner === here.me?.person.sub ? t("Du", "You") : first((people.value?.people ?? []).find((p) => p.sub === f.owner)?.name ?? ""));
  const on = $derived(f.due ? ` ${onDay(f.due)}` : "");
  const doing = new Doing();
  /** settled: they had their answer on the spot, so it is only kept. */
  const note = (form: HTMLFormElement, settled = false) =>
    doing.do(async () => {
      if (!said.words.trim()) return void ((asked = true), form.querySelector("textarea")?.focus());
      if (!(await said.ready(form))) return;
      const about = { text: said.words.trim(), channel: "phone" as const, read: true, owner: f.owner || undefined, due: f.due || undefined, urgent: f.urgent ? 2 : undefined, settled: settled || over || undefined };
      if (!(await settle(f))) return;
      // What was said about them goes along: it is looked at once more.
      const to = f.to?.id, r = await api.createRequest({ ...about, name: f.name.trim() || undefined, phone: f.phone.trim() || undefined, email: f.email.trim() || undefined, customer: to, same: (!!to && f.same) || undefined });
      const act = lastAct() || undefined;
      end();
      if (to && r.customer !== to && r.stands) return tell(r.stands, { act }), go(`/requests/${r.id}`);
      if (r.state === "done") return void tell(t("Notiert. Damit ist es erledigt.", "Noted. That settles it."), { act });
      const by = r.owner === here.me?.person.sub ? t("Du rufst", "You call") : r.ownerName ? t(`${first(r.ownerName)} ruft`, `${first(r.ownerName)} calls`) : "", on = r.dueAt ? ` ${onDay(r.dueAt)}` : "";
      tell(!r.call ? t("Notiert. Ich schreibe eine Antwort.", "Noted. I am writing an answer.") : by ? t(`Notiert. ${by}${on} zurück.`, `Noted. ${by} back${on}.`) : t(`Notiert. Der Rückruf steht${on || " jetzt"} unter Heute.`, `Noted. The call back stands under Today${on}.`), { act });
      go(`/requests/${r.id}`);
    }, true);
  let form = $state<HTMLFormElement>();
</script>

<Sheet title={t("Wer hat angerufen, und weshalb?", "Who called, and what about?")} {onclose}>
  <!-- It stays while they type: gone with the first letter, it would pull up every field below it. -->
  {#if others.length}
    <ul class="kept" aria-label={t("Noch nicht notiert", "Not noted yet")}>{#each others as [k, h] (k)}<li><span class="cut">{line(h)}</span><button type="button" class="b sm" onclick={() => goOn(k, h)}>{t("Weiterschreiben", "Go on writing")}</button><button type="button" class="b sm round" aria-label={t(`${line(h)} verwerfen`, `Drop ${line(h)}`)} onclick={() => unsent.drop(k)}><Icon name="x" size={12} /></button></li>{/each}</ul>
  {/if}
  <form id="call" class="form" bind:this={form} novalidate onsubmit={(e) => (e.preventDefault(), void note(e.currentTarget))}>
    <Say {said} label={t("Wer war es, und worum geht es?", "Who was it, and what is it about?")} hint={t("Uwe Kolb, sein Laufrad eiert. Tom soll morgen zurückrufen.", "Uwe Kolb, his wheel wobbles. Tom should call back tomorrow.")} />
    <div class="fields">
      <Whom bind:to={f.to} bind:same={f.same} bind:perhaps bind:whom={f.name} phone={f.phone} email={f.email} {said} label={t("Name, wenn bekannt", "Name, if known")} address={(a) => (f.email = a)} />
      <label class="field"><span>{t("Telefon", "Phone")}</span>{#if f.to?.phone && !f.phone}<input type="tel" value={phone} readonly />{:else}<input type="tel" bind:value={f.phone} oninput={() => f.to && (f.same = true)} autocomplete="off" />{/if}</label>
      <label class="field"><span>{t("E-Mail, dann schreibe ich", "Email, then I write")}</span>{#if f.to?.email && !f.email}<input type="email" value={email} readonly />{:else}<input type="email" bind:value={f.email} oninput={sure} autocomplete="off" />{/if}</label>
      <label class="field"><span>{t("Wer kümmert sich?", "Who takes care of it?")}</span><select bind:value={f.owner}><option value="">{t("Wer zuerst kann", "Whoever is free")}</option>{#each people.value?.people ?? [] as p (p.sub)}<option value={p.sub}>{p.sub === here.me?.person.sub ? t("Ich", "Me") : p.name}</option>{/each}</select></label>
      <label class="field"><span>{t("Bis wann?", "By when?")}</span>{#if dated}<input type="date" min={today} bind:value={f.due} />{:else}<select value={f.due} onchange={(e) => (e.currentTarget.value === "?" ? (dated = true) : (f.due = e.currentTarget.value))}><option value="">{t("Offen", "Open")}</option><option value={today}>{t("Heute", "Today")}</option><option value={tomorrow}>{t("Morgen", "Tomorrow")}</option>{#if f.due && f.due !== today && f.due !== tomorrow}<option value={f.due}>{onDay(f.due).replace(/^./, (c) => c.toUpperCase())}</option>{/if}<option value="?">{t("Tag wählen", "Pick a day")}</option></select>{/if}</label>
      <label class="hurry"><input type="checkbox" bind:checked={f.urgent} />{t("Eilt", "Urgent")}</label>
    </div>
    <div class="more" use:more={"y"}><Belongs to={f.to} {perhaps} email={f.email} yes={(c) => ((f.to = c), (f.same = true))} ask={t("Ging es darum?", "Was it about that?")} go={t("Dann sag es mir dort", "Then tell me there")} away={(open) => (said.words.trim() && unsent.put(`note/${open}`, { text: said.words }), end())} /><Knows text={said.words} /></div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <Then missing={asked && !said.words.trim() ? t("Ein Satz genügt.", "One sentence is enough.") : ""}>
      {#if !said.words.trim()}{t("Daraus wird eine Anfrage, um die sich jemand kümmert.", "It becomes a request that somebody takes care of.")}
      {:else if over}{t("Damit ist es erledigt, ich halte es nur fest.", "That settles it, I only keep it.")}
      {:else if f.calls || !email}{by ? (by === "Du" ? t(`Danach rufst du ${who}${on} zurück.`, "") : t(`Danach ruft ${by} ${who}${on} zurück.`, `${by} then ${by === "You" ? "call" : "calls"} ${who} back${on}.`)) : t(`Der Rückruf steht danach${on} für alle unter Heute.`, `The call back then stands under Today for everyone${on}.`)}
      {:else}{t(`Danach schreibe ich eine Antwort an ${email}.`, `I then write an answer to ${email}.`)}{/if}
    </Then>
    <button class="b p l" form="call" disabled={doing.now}>{t("Notieren", "Note it")}</button><button class="b l" disabled={doing.now} onclick={() => form && note(form, true)}>{t("Schon beantwortet", "Answered already")}</button>{#if some}<button class="b l" onclick={end}>{t("Verwerfen", "Drop it")}</button>{:else}<button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/if}
  {/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  .kept {
    display: grid;
    gap: 6px;
    margin-bottom: 16px;
  }
  .kept li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 8px 8px 14px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  .kept span {
    flex: 1;
    min-width: 0;
  }
  .hurry {
    display: flex;
    align-items: center;
    align-self: end;
    gap: 8px;
    min-height: 40px;
  }
  /* What may come while they type has its room, so the button below stays where it is. */
  .more {
    display: grid;
    align-content: start;
    gap: 8px;
    min-height: 148px;
  }
  /* A window that has more room than the form needs would grow with it. */
  @media (min-width: 45.01em) and (min-height: 801px) {
    .more {
      height: 148px;
      overflow-y: auto;
    }
  }
</style>

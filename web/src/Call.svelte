<script lang="ts">
  // Someone called, or stood in the shop: who, and what about. Who calls back and by when can stand in the same
  // sentence. The rest goes on like with any other request.
  import { ahead, call, data, day, Doing, first, go, here, lastAct, local, onDay, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { api } from "./api.ts";
  import { unsent } from "./kept.ts";
  import Knows from "./Knows.svelte";
  import Whom, { type Known } from "./Whom.svelte";

  let { onclose }: { onclose: () => void } = $props();
  // Closed by accident or for a customer at the counter, it is kept. The next call begins empty all the same.
  type Half = { who: string; to?: Known; text: string; email: string; phone: string; owner: string; due: string; urgent: boolean };
  const none: Half = { who: "", text: "", email: "", phone: "", owner: "", due: "", urgent: false };
  let at = $state(`call/${Date.now()}`), x = $state<Half>({ ...none });
  const others = $derived(unsent.all<Half>("call").filter(([k]) => k !== at));
  const some = $derived(!!(x.to || x.who.trim() || x.text.trim() || x.email.trim() || x.phone.trim()));
  let done = false;
  $effect(() => {
    const now = $state.snapshot(x);
    if (!done) untrack(() => (some ? unsent.put(at, now) : unsent.drop(at)));
  });
  const end = () => ((done = true), unsent.drop(at), onclose());
  const goOn = (k: string, h: Half) => ((at = k), (x = { ...none, ...h }));
  const line = (h: Half) => [h.to?.name || h.who, h.text.replace(/\s+/g, " ")].filter(Boolean).join(": ") || h.phone || h.email;
  let field = $state<HTMLTextAreaElement>(), asked = $state(false), dated = $state(false);
  const people = data(() => call<{ people: { sub: string; name: string }[] }>("listPeople"), ["kit_person"]);
  const today = local(new Date().toISOString()).slice(0, 10), tomorrow = local(ahead(1, 12)).slice(0, 10);
  const doing = new Doing();
  /** settled: they had their answer on the spot, so it is only kept. */
  const note = (settled = false) =>
    doing.do(async () => {
      if (!x.text.trim()) return void ((asked = true), field?.focus());
      const about = { text: x.text.trim(), channel: "phone" as const, owner: x.owner || undefined, due: x.due || undefined, urgent: x.urgent ? 2 : undefined, phone: x.phone.trim() || undefined, settled: settled || undefined };
      const r = await api.createRequest({ ...about, ...(x.to ? { customer: x.to.id } : { name: x.who.trim(), email: x.email.trim() }) });
      const act = lastAct() || undefined;
      end();
      if (r.state === "done") return void tell(t("Notiert. Damit ist es erledigt.", "Noted. That settles it."), { act });
      const by = r.owner === here.me?.person.sub ? t("Du rufst", "You call") : r.ownerName ? t(`${first(r.ownerName)} ruft`, `${first(r.ownerName)} calls`) : "", on = r.dueAt ? ` ${onDay(r.dueAt)}` : "";
      tell(!r.call ? t("Notiert. Ich schreibe eine Antwort.", "Noted. I am writing an answer.") : by ? t(`Notiert. ${by}${on} zurück.`, `Noted. ${by} back${on}.`) : t(`Notiert. Der Rückruf steht${on || " jetzt"} unter Heute.`, `Noted. The call back stands under Today${on}.`));
      go(`/requests/${r.id}`);
    }, true);
</script>

<Sheet title={t("Wer hat angerufen?", "Who called?")} {onclose}>
  {#if !some && others.length}
    <ul class="kept" aria-label={t("Noch nicht notiert", "Not noted yet")}>{#each others as [k, h] (k)}<li><span class="cut">{line(h)}</span><button type="button" class="b sm" onclick={() => goOn(k, h)}>{t("Weiterschreiben", "Go on writing")}</button><button type="button" class="b sm round" aria-label={t(`${line(h)} verwerfen`, `Drop ${line(h)}`)} onclick={() => unsent.drop(k)}><Icon name="x" size={12} /></button></li>{/each}</ul>
  {/if}
  <form id="call" class="form" novalidate onsubmit={(e) => (e.preventDefault(), void note())}>
    {#key at}<Whom bind:to={x.to} bind:whom={x.who} label={t("Name (geht auch ohne)", "Name (works without, too)")} picked={() => field?.focus()} away={(open) => (x.text.trim() && unsent.put(`note/${open}`, { text: x.text }), end())} belongs={{ ask: t("Ging es darum?", "Was it about that?"), go: t("Dann sag es mir dort", "Then tell me there") }} />{/key}
    <label class="field"><span>{t("Worum geht es?", "What is it about?")}</span><textarea bind:this={field} bind:value={x.text} aria-invalid={asked && !x.text.trim()} onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && (e.preventDefault(), void note())} placeholder={t("Sein Laufrad eiert. Tom soll nachmittags zurückrufen.", "His wheel wobbles. Tom should call back in the afternoon.")}></textarea>
      {#if asked && !x.text.trim()}<small class="t2" role="alert">{t("Ein Satz genügt.", "One sentence is enough.")}</small>{/if}</label>
    <Knows text={x.text} />
    {#if !x.to || !x.to.phone || !x.to.email}<div class="two">
      {#if !x.to?.phone}<label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={x.phone} autocomplete="off" /></label>{/if}
      {#if !x.to}<label class="field"><span>{t("E-Mail, dann schreibe ich", "Email, then I write")}</span><input type="email" bind:value={x.email} autocomplete="off" /></label>{/if}
    </div>{/if}
    <div class="two three">
      <label class="field"><span>{t("Wer kümmert sich?", "Who takes care of it?")}</span><select bind:value={x.owner}><option value="">{t("Wer zuerst kann", "Whoever is free")}</option>{#each people.value?.people ?? [] as p (p.sub)}<option value={p.sub}>{p.sub === here.me?.person.sub ? t("Ich", "Me") : p.name}</option>{/each}</select></label>
      <label class="field"><span>{t("Bis wann?", "By when?")}</span>{#if dated || (x.due && x.due !== today && x.due !== tomorrow)}<input type="date" min={today} bind:value={x.due} />{:else}<select value={x.due} onchange={(e) => (e.currentTarget.value === "?" ? (dated = true) : (x.due = e.currentTarget.value))}><option value="">{t("Offen", "Open")}</option><option value={today}>{t("Heute", "Today")}</option><option value={tomorrow}>{t("Morgen", "Tomorrow")}</option><option value="?">{t("Tag wählen", "Pick a day")}</option></select>{/if}</label>
      <label class="hurry"><input type="checkbox" bind:checked={x.urgent} />{t("Eilt", "Urgent")}</label>
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form="call" disabled={doing.now}>{t("Notieren", "Note it")}</button><button class="b l" disabled={doing.now} onclick={() => note(true)}>{t("Schon beantwortet", "Answered already")}</button>{#if some}<button class="b l" onclick={end}>{t("Verwerfen", "Drop it")}</button>{:else}<button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/if}{/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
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
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(200px, 100%), 1fr));
    align-items: end;
    gap: 16px;
  }
  .three {
    grid-template-columns: 1fr 1fr auto;
  }
  .hurry {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
  }
  @media (max-width: 480px) {
    .three {
      grid-template-columns: 1fr 1fr;
    }
  }
</style>

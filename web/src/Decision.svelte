<script lang="ts">
  // One thing a person decides: who asks what, what the agent prepared, and a
  // yes. What is not right is said in words, and it comes back better.
  import { asFault, call, day, Doing, first, lastAct, t, tell, upload, wrong } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu, { type Item } from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { api, since, tongue, type Checked, type Decision, type Message } from "./api.ts";
  import Attached from "./Attached.svelte";
  import { looks } from "./cards.ts";
  import Goes from "./Goes.svelte";
  import Letter from "./Letter.svelte";
  import Quote from "./Quote.svelte";

  let { d, people = [], bare = false, gone }: { d: Decision; people?: { sub: string; name: string }[]; /** On the request's own page: who and what stand there already. */ bare?: boolean; gone?: () => void } = $props();
  const card = $derived(d.card), r = $derived(d.request), kind = $derived(card.kind);
  const input = $derived(card.input as Record<string, any>);
  let text = $state(untrack(() => String((d.card.input as Record<string, any>).text ?? "")));
  let say = $state(""), telling = $state(false), field = $state<HTMLInputElement | HTMLTextAreaElement>();
  const doing = new Doing();
  let unsure = $state(false);
  let own = $state(false); // answering by hand where the agent had only a question
  const letter = $derived(kind === "sendAnswer" || kind === "bare" || own);
  // What one says to a question stands in the card itself: there the bar would only cover it.
  const bar = $derived(!unsure && (letter || (kind !== "question" && kind !== "handover")));
  const holds = $derived(d.check?.holds ?? []);
  // The last answer came back: this one needs an address that works.
  const back = $derived(kind === "sendAnswer" && d.check?.back?.why !== "here" ? d.check?.back : undefined);
  let to = $state(untrack(() => d.check?.back?.meant || (d.check?.back?.why === "gone" ? "" : (d.request?.email ?? ""))));
  const nowhere = $derived(!!back && (!/^\S+@\S+\.\S+$/.test(to.trim()) || (back.why === "gone" && to.trim().toLowerCase() === back.to)));
  // What has to be done beside the answer stands there itself.
  const why = $derived(holds.find((h) => h.code !== "besides"));
  const grave = $derived(["danger", "law", "privacy", "staff", "press", "cancel"].includes(why?.code ?? ""));
  // What goes along: files, and copies to whom the customer copied in.
  let along = $state<{ id: number; name: string }[]>(untrack(() => [...(d.check?.files ?? [])]));
  let picker = $state<HTMLInputElement>(), over = $state(false), only = $state(untrack(() => !!(d.card.input as Record<string, any>).private));
  const putting = new Doing();
  const attach = (files: Iterable<File> | null | undefined) => {
    const l = [...(files ?? [])];
    if (l.length) void putting.do(async () => { for (const f of l) along.push(await upload(f)); }, true);
  };
  let live = $state.raw<Checked>();
  // Where it goes: with an answer that came back, the field above says so.
  const goes = $derived.by(() => {
    const c = live ?? d.check;
    return c && back ? { ...c, to: undefined } : c;
  });
  // The people here read another language than the customer.
  const foreign = $derived(!!r?.lang && (!!d.ours || !!input.ours) ? r.lang : "");
  const translate = () => said(t(`Antworte genau das, in der Sprache, in der angefragt wurde: ${text}`, `Answer exactly this, in the language of the request: ${text}`));
  // Someone asks what we know about them: it is one press away, with the answer.
  const theirs = $derived(!!r?.kinds?.includes("privacy") && !along.some((f) => /^(Auskunft|Your data)/.test(f.name)));
  const collect = () => putting.do(async () => void along.push((await api.collectCustomer({ customer: r!.customer })).file), true);

  // The next card takes this one's place as soon as it is settled: what is still said about it is read before.
  const send = () =>
    doing.do(async () => {
      const { id, name, email } = r!;
      const files = along.map((f) => f.id), same = JSON.stringify(files) === JSON.stringify(input.files ?? []);
      const changes = { ...(text !== input.text && { text }), ...(back && to.trim() !== email && { to: to.trim() }), ...(!same && { files }), ...(only && { private: true }) };
      if (kind === "sendAnswer" && card.id) await call("acceptProposal", { id: card.id, changes: Object.keys(changes).length ? changes : undefined });
      else await api.sendAnswer({ request: id, text, files, private: only || undefined });
      gone?.();
      const m = (await api.getRequest({ request: id })).messages.findLast((x: Message) => x.dir === "out");
      if (m?.state === "leaving") tell(t(`Geht an ${first(name)} raus.`, `On its way to ${first(name)}.`), { button: { label: t("Zurückholen", "Recall"), press: () => void api.recallAnswer({ message: m.id }).then(() => tell(t("Zurückgeholt.", "Recalled.")), wrong) } });
      else if (!email) tell(t(`${first(name)} hat keine Mailadresse. Ich habe notiert, dass du es gesagt hast.`, `${first(name)} has no mail address. I noted that you told them.`));
    }, true);
  /** Runs a step, says what came of it, and makes room for the next card. */
  const settle = (step: () => Promise<unknown>, did: string, o: { undo?: boolean } = {}, quiet = false) =>
    doing.do(async () => {
      await step();
      tell(did, o.undo ? { act: lastAct() || undefined } : {});
      gone?.();
    }, quiet);
  const said = (words: string) =>
    settle(() => (kind === "question" || kind === "handover" ? call("acceptProposal", { id: card.id, changes: { text: words } }) : api.tellAgent({ request: r!.id, text: words })), t(`Gut. Ich schreibe ${first(r!.name)}.`, `Good. I am writing to ${first(r!.name)}.`), {}, true);
  const yes = (did: string) => settle(() => call("acceptProposal", { id: card.id, changes: kind === "sudden" && text !== input.text ? { text } : undefined }), did, { undo: kind !== "sudden" }, true);
  const no = (did: string) => settle(() => call("declineProposal", { id: card.id }), did, { undo: true });
  /** Tells the customer at once what the card offers; the question or the task stays. */
  let word = $state(untrack(() => String((d.card.input as Record<string, any>).meanwhile ?? ""))), told = $state(false);
  const wording = new Doing();
  const tellNow = () => wording.do(async () => (await api.sendWord({ request: r!.id, text: word, ours: word === input.meanwhile ? input.meanwhileOurs : undefined }), (told = true), tell(t(`${first(r!.name)} weiß Bescheid.`, `${first(r!.name)} knows.`))), true);
  const later = (days: number) => {
    const x = new Date();
    x.setDate(x.getDate() + days);
    x.setHours(7, 0, 0, 0);
    return settle(() => call("postponeProposal", { id: card.id, until: x.toISOString().replace(/\.\d+Z/, "Z") }), t(`Kommt ${day(x.toISOString())} wieder.`, `Comes back ${day(x.toISOString())}.`), { undo: true });
  };
  const close = (aside: boolean, did = aside ? t("Beiseitegelegt.", "Set aside.") : t("Abgeschlossen, ohne Antwort.", "Closed without an answer.")) => settle(() => api.closeRequest({ request: r!.id, aside }), did, { undo: true });
  const give = (p: { sub: string; name: string }) => settle(() => api.changeRequest({ request: r!.id, owner: p.sub }), t(`Liegt jetzt bei ${first(p.name)}.`, `${first(p.name)} has it now.`), { undo: true });
  const ways = $derived<Item[]>([
    ...(back && r ? [{ label: t("Am Telefon geklärt", "Settled on the phone"), press: () => close(false, t("Gut, abgeschlossen.", "Good, closed.")) } as Item] : []),
    ...(card.id ? [{ label: t("Morgen wieder", "Again tomorrow"), press: () => later(1) } as Item] : []),
    ...(r ? people.filter((p) => p.sub !== r.owner).slice(0, 6).map((p): Item => ({ label: t(`An ${first(p.name)} geben`, `Give it to ${first(p.name)}`), press: () => give(p) })) : []),
    ...(r ? (["-", { label: t("Braucht keine Antwort", "Needs no answer"), press: () => close(false) }, { label: t("Ist keine Anfrage", "Is no request"), press: () => close(true) }] as Item[]) : []),
  ]);
  const tellMe = () => ((telling = true), setTimeout(() => field?.focus()));
  const hint = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘ ↵" : t("Strg + Enter", "Ctrl + Enter");
  const keys = (e: KeyboardEvent) => {
    if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && letter && !telling && !nowhere) (e.preventDefault(), void send());
  };
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<article class="d" class:over tabindex="-1" aria-label={card.title} onkeydown={keys} ondragover={(e) => letter && (e.preventDefault(), (over = true))} ondragleave={() => (over = false)} ondrop={(e) => letter && (e.preventDefault(), (over = false), attach(e.dataTransfer?.files))}>
  {#if r && !bare}
    <header>
      <Avatar name={r.name} size={44} />
      <div class="mid">
        <h2><a href="/requests/{r.id}">{r.name}</a></h2>
        <p class="t2 small">
          {#if r.waitsSince}<span class:late={Date.now() - +new Date(r.waitsSince) > 4 * 36e5}>{t(`wartet seit ${since(r.waitsSince)}`, `waiting for ${since(r.waitsSince)}`)}</span>{/if}{#if r.topicTitle}<a class="lk2" href="/topics/{r.topic}">{r.topicTitle}</a>{/if}{#if r.urgent > 0 && r.urgentWhy}<span class="urgent">{r.urgentWhy}</span>{/if}
        </p>
      </div>
    </header>
    <blockquote><Quote text={d.asked ?? ""} ours={d.ours} lang={r.lang} cut={300} /><Attached files={d.files ?? []} small /></blockquote>
  {/if}

  {#snippet meanwhile()}{#if word && r?.email && !told}
    <div class="mean">
      <p class="small t2">{t(`Das könnte ${first(r.name)} jetzt schon hören:`, `${first(r.name)} could hear this right now:`)}</p>
      <textarea bind:value={word} rows="1" aria-label={t("Schon mal Bescheid geben", "Send word in the meantime")}></textarea>
      {#if input.meanwhileOurs}<p class="small t2">{input.meanwhileOurs}</p>{/if}
      <div><button class="b sm" disabled={wording.now || !word.trim()} onclick={tellNow}><Icon name="up" size={14} />{t("Schon mal senden", "Send this now")}</button><span class="small t2">{t("Die Antwort kommt danach.", "The answer comes after it.")}</span></div>
      {#if wording.fault}<Fault fault={asFault(wording.fault)} small />{/if}
    </div>
  {/if}{/snippet}
  {#snippet ours()}<div class="ours" class:old={text !== input.text}><p class="small">{text === input.text ? t("Das steht darin", "This is what it says") : t("Das stand darin, bevor du es geändert hast", "What it said before you changed it")}</p><p>{input.ours}</p></div>{/snippet}
  {#if letter && r}
    {#if back && bare}
      <!-- It stands below the message that came back. -->
    {:else if why && kind === "sendAnswer"}
      <p class="why" class:grave><Icon name={grave ? "warn" : "info"} size={16} /><span>{why.says}{#if grave}{" "}{t("Lies sie bitte genau.", "Please read it closely.")}{/if}</span></p>
    {:else if kind === "bare"}
      <p class="why"><Icon name="info" size={16} /><span>{t("Dazu habe ich noch keine Antwort geschrieben.", "I have not written an answer to this yet.")}</span></p>
    {/if}
    {#if input.besides}<p class="why besides"><Icon name="todo" size={16} /><span><b>{t("Außerdem zu tun:", "Also to do:")}</b> {input.besides}</span></p>{/if}
    {#if back}
      <label class="field to"><span>{back.why === "gone" ? t("Richtige Adresse", "The right address") : t("Noch einmal an", "Once more to")}</span><input type="email" autocomplete="off" bind:value={to} placeholder={t("name@beispiel.de", "name@example.com")} /></label>
    {/if}
    <Letter request={r.id} {text} topics={input.topics ?? []} more={{ to: input.to, files: input.files, private: input.private }} check={d.check} change={(x) => (text = x)} bind:unsure seen={(c) => (live = c)} ending={!!r.email} place={r.email ? "" : t("Was hast du gesagt?", "What did you tell them?")} beside={input.ours ? ours : undefined}>
      <Goes check={goes} name={r.name} files={along} drop={(i) => along.splice(i, 1)} {only} flip={() => (only = !only)} />
      {#snippet tools()}<button type="button" class="b sm" disabled={putting.now} onclick={() => picker?.click()}><Icon name="clip" size={14} />{t("Anhängen", "Attach")}</button><input type="file" multiple hidden bind:this={picker} onchange={(e) => (attach(e.currentTarget.files), (e.currentTarget.value = ""))} />{/snippet}
    </Letter>
    {#if putting.fault}<Fault fault={asFault(putting.fault)} small />{/if}
    {#if theirs}<p class="offer"><span>{t(`${first(r.name)} hat ein Recht darauf, zu erfahren, was wir gespeichert haben.`, `${first(r.name)} has a right to know what we hold.`)}</span><button class="b sm" disabled={putting.now} onclick={collect}><Icon name="clip" size={14} />{t("Alles zusammenstellen und anhängen", "Collect it all and attach it")}</button></p>{/if}
    {#if foreign && kind !== "sendAnswer" && text.trim()}<p class="offer"><span>{t(`Angefragt wurde auf ${tongue(foreign)}.`, `The request is in ${tongue(foreign)}.`)}</span><button class="b sm" disabled={doing.now} onclick={translate}><Icon name="ai" size={14} />{t("Von mir übersetzen lassen", "Have me translate it")}</button></p>{/if}
    {#if input.promise}<p class="small t2 promise"><Icon name="calendar" size={14} />{t(`Darin versprichst du etwas bis ${day(input.promiseDay)}: ${input.promise}. Ich erinnere dich.`, `It promises something by ${day(input.promiseDay)}: ${input.promise}. I will remind you.`)}</p>{/if}
  {:else if kind === "question"}
    <div class="ask">
      <h3>{card.title}</h3>
      {#if card.why}<p class="t2">{card.why}</p>{/if}
      <form onsubmit={(e) => (e.preventDefault(), say.trim() && void said(say.trim()))}>
        <input class="in" bind:value={say} placeholder={t("Ein Satz genügt mir", "One sentence is enough")} aria-label={card.title} />
        <button class="b p l" disabled={!say.trim() || doing.now}>{t("Sagen", "Tell")}</button>
      </form>
      {@render meanwhile()}
    </div>
  {:else if kind === "handover"}
    <div class="ask">
      <p class="small t2">{t("Das kann nur einer von euch:", "Only one of you can do this:")}</p>
      <h3>{card.title}</h3>
      {#if card.why}<p class="t2">{card.why}</p>{/if}
      <form onsubmit={(e) => (e.preventDefault(), void said(say.trim() || t("Ist erledigt.", "It is done.")))}>
        <input class="in" bind:value={say} placeholder={t("Ein Satz dazu (freiwillig)", "A word about it (optional)")} aria-label={t("Was soll ich dazu schreiben?", "What should I write about it?")} />
        <button class="b p l" disabled={doing.now}>{t("Ist erledigt", "It is done")}</button>
      </form>
      {@render meanwhile()}
    </div>
  {:else if kind === "sudden" || kind === "growing"}
    <div class="ask">
      <h2>{card.title}</h2>
      {#if card.why}<p class="lead">{card.why}</p>{/if}
      {#if card.without}<p class="end"><Icon name="arrow" size={16} /><span>{card.without}</span></p>{/if}
      {#if kind === "sudden" && d.same?.length}
        <div class="faces">{#each d.same.slice(0, 8) as p (p.id)}<a href="/requests/{p.id}" title={p.name}><Avatar name={p.name} size={32} /></a>{/each}<span class="t2 small">{t(`${d.same.length} warten auf eine Antwort`, `${d.same.length} are waiting for an answer`)}</span></div>
        <label class="field"><span>{t("Das schreibe ich allen, jedem mit seinem Namen", "I write this to all of them, each by name")}</span><textarea bind:value={text}></textarea></label>
      {/if}
    </div>
  {:else if kind === "trustTopic"}
    <div class="ask">
      <h2>{card.title}</h2>
      <p class="lead">{card.why}</p>
      {#if d.topic}
        <div class="tells"><p class="small t2">{t("Das würde ich sagen:", "I would say this:")}</p><p>{d.topic.tell}</p></div>
        <p class="small t2">{t("Beschwerden, Kündigungen, Rechtliches und alles, was ich nicht belegen kann, kommen weiter zu dir. Ändern kannst du es jederzeit.", "Complaints, cancellations, legal matters and anything I cannot trace still come to you. You can change this at any time.")}</p>
      {/if}
    </div>
  {:else if kind === "keep"}
    <div class="ask">
      <h2>{card.title}</h2>
      <p class="lead">{card.why}</p>
      {#if d.topic}<div class="tells"><p class="small t2">{t(`Neu in „${d.topic.title}“:`, `New in “${d.topic.title}”:`)}</p><p>{input.tell ?? input.how}</p></div>{/if}
    </div>
  {:else}
    <div class="ask">
      <h2>{card.title}</h2>
      {#if card.why}<p class="lead">{card.why}</p>{/if}
      {#if input.text}<div class="tells"><p>{input.text}</p></div>{/if}
      {#if card.without}<p class="small t2">{t("Wenn nicht: ", "If not: ")}{card.without}</p>{/if}
    </div>
  {/if}

  {#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}

  {#if telling}
    <form class="tell" onsubmit={(e) => (e.preventDefault(), say.trim() && void said(say.trim()))}>
      <input class="in" bind:this={field} bind:value={say} placeholder={t("Was soll anders sein? Zum Beispiel: Biete ihr einen Rückruf an.", "What should be different? Such as: Offer her a call back.")} aria-label={t("Was soll anders sein?", "What should be different?")} onkeydown={(e) => e.key === "Escape" && ((telling = false), e.stopPropagation())} />
      <button class="b p l" disabled={!say.trim() || doing.now}>{t("Neu schreiben", "Write anew")}</button>
      <button type="button" class="b q l" onclick={() => (telling = false)}>{t("Doch nicht", "Never mind")}</button>
    </form>
  {:else}
    {#if bar}<div class="veil" aria-hidden="true"><i></i></div>{/if}
    <div class={["acts", bar && "bar"]}>
      {#if letter}
        <button class="b p l" disabled={doing.now || !text.trim() || nowhere} onclick={send} title={hint} aria-keyshortcuts="Control+Enter Meta+Enter"><Icon name={r?.email ? "up" : "check"} size={14} />{r?.email ? t("Senden", "Send") : t("Ist gesagt", "I told them")}</button>
        <button class="b l" disabled={doing.now} onclick={tellMe}><Icon name="ai" size={14} />{t("Sag, was anders soll", "Say what to change")}</button>
      {:else if kind === "question" || kind === "handover"}
        <button class="b l" onclick={() => (own = true)}><Icon name="write" size={14} />{t("Selbst antworten", "Answer it myself")}</button>
      {:else if kind === "sudden"}
        <button class="b p l" disabled={doing.now || !text.trim()} onclick={() => yes(t("Alle haben Bescheid.", "Everyone knows."))}><Icon name="up" size={14} />{t(`An alle ${d.same?.length ?? 0} senden`, `Send to all ${d.same?.length ?? 0}`)}</button>
        <button class="b l" onclick={() => no(t("Gut, dann beantworte ich sie einzeln.", "All right, I answer them one by one."))}>{t("Lieber einzeln", "Rather one by one")}</button>
      {:else if kind === "growing"}
        <button class="b p l" disabled={doing.now} onclick={() => yes(t("Gut, ich behalte es im Blick.", "Good, I keep an eye on it."))}>{t("Danke, wir kümmern uns", "Thanks, we take care of it")}</button>
        {#if d.topic}<a class="b l" href="/topics/{d.topic.id}">{t("Wer fragt danach?", "Who is asking?")}</a>{/if}
      {:else if kind === "trustTopic"}
        <button class="b p l" disabled={doing.now} onclick={() => yes(t(`Gut. „${d.topic?.title}“ beantworte ich ab jetzt allein.`, `Good. From now on I answer “${d.topic?.title}” by myself.`))}><Icon name="check" size={14} />{t("Ja, mach das allein", "Yes, do it by yourself")}</button>
        <button class="b l" disabled={doing.now} onclick={() => no(t("Gut, ich zeige dir weiter jede.", "All right, I go on showing you each one."))}>{t("Zeig mir weiter jede", "Keep showing me each")}</button>
      {:else if kind === "keep"}
        <button class="b p l" disabled={doing.now} onclick={() => yes(t("Gemerkt.", "Kept in mind."))}><Icon name="check" size={14} />{t("Ja, merk dir das", "Yes, keep it")}</button>
        <button class="b l" disabled={doing.now} onclick={() => no(t("Gut, das galt nur dieses Mal.", "All right, it was only for this time."))}>{t("Nur dieses Mal", "Only this time")}</button>
      {:else}
        {@const look = looks[card.op ?? ""]}
        <button class="b p l" disabled={doing.now} onclick={() => yes(look?.did ? t(look.did.de, look.did.en) : t("Erledigt.", "Done."))}><Icon name="check" size={14} />{look?.yes ? t(look.yes.de, look.yes.en) : t("Ja, machen", "Yes, do it")}</button>
        <button class="b l" disabled={doing.now} onclick={() => no(t("Gut, dann nicht.", "All right, then not."))}>{t("Lieber nicht", "Rather not")}</button>
      {/if}
      {#if ways.length}<Menu label={t("Mehr", "More")} class="b l round" items={ways}><Icon name="dots" size={16} /></Menu>{/if}
    </div>
  {/if}
</article>

<style>
  .d {
    outline: 0;
  }
  .over {
    outline: 2px dashed var(--mute);
    outline-offset: 10px;
    border-radius: var(--r-md);
  }
  .ours {
    padding: 16px 18px;
    border-top: 1px solid var(--hl);
    color: var(--t2);
    line-height: 1.6;
    white-space: pre-line;
  }
  .ours .small {
    margin-bottom: 4px;
    color: var(--mute);
    line-height: 1.75;
  }
  .old {
    opacity: 0.55;
  }
  @container (min-width: 620px) {
    .ours {
      border-top: 0;
      border-left: 1px solid var(--hl);
    }
  }
  .offer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .d {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  header {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  header .mid {
    min-width: 0;
  }
  h2 {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.25;
    text-wrap: balance;
  }
  h3 {
    max-width: 34ch;
    font-size: 22px;
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.25;
    text-wrap: balance;
  }
  header p {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 21px;
    margin-top: 2px;
    overflow: clip;
  }
  /* What begins a line has its stroke outside, where nobody sees it. */
  header p > * {
    position: relative;
  }
  header p > *::before {
    content: "";
    position: absolute;
    top: 50%;
    left: -11px;
    width: 1px;
    height: 10px;
    background: var(--hl3);
    transform: translateY(-50%);
  }
  .lk2:hover {
    color: var(--ink);
  }
  .late {
    color: var(--ink);
    font-weight: 500;
  }
  .urgent {
    color: var(--warn-ink);
    font-weight: 500;
  }
  blockquote {
    max-width: 72ch;
    margin: 0;
    padding-left: 16px;
    border-left: 2px solid var(--hl3);
    color: var(--t2);
    line-height: 1.55;
  }
  .why {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    color: var(--t2);
    line-height: 1.45;
  }
  .why :global(svg) {
    margin-top: 2px;
  }
  .grave,
  .besides {
    color: var(--ink);
    font-weight: 500;
  }
  .grave :global(svg) {
    color: var(--warn);
  }
  .to {
    max-width: 420px;
  }
  .promise {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .ask {
    display: grid;
    gap: 10px;
  }
  .ask .lead {
    line-height: 1.5;
  }
  .ask form,
  .tell {
    display: flex;
    gap: 8px;
    margin-top: 6px;
  }
  .in {
    min-height: 44px;
  }
  .ask form .b,
  .tell .b {
    height: 44px;
  }
  .mean {
    display: grid;
    gap: 8px;
    margin-top: 6px;
    padding: 14px 18px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .mean textarea {
    min-height: 0;
    padding: 0;
    border: 0;
    background: none;
    line-height: 1.55;
    resize: none;
    field-sizing: content;
  }
  .mean div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
  }
  .end {
    display: flex;
    gap: 10px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-weight: 500;
    line-height: 1.45;
  }
  .end :global(svg) {
    margin-top: 2px;
  }
  .faces {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: 6px;
  }
  .faces a {
    border-radius: 50%;
    transition: transform var(--d2) var(--ease);
  }
  .faces a:hover {
    transform: translateY(-3px);
  }
  .faces span {
    margin-left: 8px;
  }
  .acts :global(.b.l.round) {
    width: var(--h-l);
  }
  /* The yes stays in reach while one reads: above the line, as long as the card is in sight. Not on a
     phone, where it would cover what is to be read, and not where a fact in the answer stands nowhere:
     then one meets that first. */
  .veil {
    display: none;
  }
  @media (min-width: 721px) {
    .bar {
      position: sticky;
      z-index: 2;
      bottom: 92px;
    }
    /* What runs on below fades out before it, down to the lower edge of the window (as in the kit's Proposal). */
    .veil {
      position: absolute;
      z-index: 1;
      inset: 0 -4px;
      display: flex;
      align-items: flex-end;
      overflow: clip;
      pointer-events: none;
    }
    .veil i {
      position: sticky;
      bottom: 0;
      flex: 1;
      height: 156px;
      margin-bottom: -92px;
      background: linear-gradient(var(--shade, var(--surface)), var(--shade, var(--surface))), var(--bg-page);
      mask: linear-gradient(transparent, #000 20px);
    }
  }
  .tells {
    display: grid;
    gap: 6px;
    padding: 14px 18px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.55;
    white-space: pre-line;
  }
  @media (max-width: 720px) {
    .ours {
      padding: 14px;
    }
    .acts {
      gap: 6px;
    }
    .acts :global(.b.l) {
      padding: 0 13px;
      font-size: var(--t-sm);
    }
    .acts :global(.b.l.round) {
      padding: 0;
    }
    .ask form,
    .tell {
      flex-wrap: wrap;
    }
    .ask form .in,
    .tell .in {
      flex-basis: 100%;
    }
  }
</style>

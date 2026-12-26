<script lang="ts">
  // One matter of one customer: what was said, what waits for a decision,
  // and who they are.
  import { ago, asFault, call, data, day, Doing, go, lang, onDay, t, talk, tell, time, wrong, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu, { type Item } from "@cell/app/Menu.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { copyOf } from "@cell/app/person";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { untrack } from "svelte";
  import { api, backAt, called, first, live, needs, spanOf, tongue, type Decision, type Message } from "../api.ts";
  import Attached from "../Attached.svelte";
  import Card from "../Decision.svelte";
  import Erase from "../Erase.svelte";
  import { join, part } from "../join.ts";
  import Judge from "../Judge.svelte";
  import { unsent } from "../kept.ts";
  import Quote from "../Quote.svelte";
  import Ring from "../Ring.svelte";

  let { id, me, decisions }: { id: number; me: Me; decisions: Decision[] } = $props();
  const whole = data(() => api.getRequest({ request: id }), live);
  const people = data(() => call<{ people: { sub: string; name: string }[] }>("listPeople"), ["kit_person"]);
  const topics = data(() => api.listTopics(), ["topic"]);
  const w = $derived(whole.value), r = $derived(w?.request), c = $derived(w?.customer);
  // Anyone can type anyone's address there. A mail from it settles that.
  const typed = $derived(r?.channel === "page" && !w?.messages.some((m) => m.dir === "in" && m.via === "mail"));
  const newest = $derived(w?.messages.findLast((m) => m.dir === "in"));
  // The last answer it gave by itself can be read over, unless another waits or they said it helped.
  const alone = $derived.by(() => {
    const m = w?.messages.findLast((m) => m.dir === "out");
    return m?.author === "agent" && m.state === "sent" && !m.seen && !w?.cards.length && !(r && r.happy > 0) ? m.id : 0;
  });
  // Half an answer lies open again right away; pressed just now, the keyboard goes into it.
  let own = $state(false), pressed = $state(false);
  const write = () => ((own = true), (pressed = true));
  let ringing = $state(false), words = $state(""), typing = $state(false);
  // Done with this one: who waits next is one key away.
  let settled = $state(false);
  $effect.pre(() => {
    const at = id;
    own = untrack(() => !!unsent.about(at));
    pressed = settled = ringing = false;
    words = untrack(() => unsent.get<{ text: string }>(`note/${at}`)?.text ?? "");
  });
  const next = $derived(decisions.find((d) => d.request && d.request.id !== id));
  const gone = (answered: boolean) => ((own = pressed = ringing = typing = false), (words = ""), (settled ||= answered), void whole.again());
  // We wrote first, and they have not answered: until then nobody waits for us.
  const begun = $derived(r?.channel === "us" && !newest);
  const tells = $derived(begun && !w?.messages.some((m) => m.dir === "out") ? w?.messages.find((m) => m.dir === "note" && m.author === "person")?.text : undefined);
  const cards = $derived.by<Decision[]>(() => {
    if (!w || !r) return [];
    const began = w.messages.slice(w.messages.findLastIndex((m) => m.dir === "out") + 1).findLast((m) => m.dir === "note" && m.draft)?.draft;
    const l = w.cards.filter((c) => !c.ref?.startsWith("todo/")).map((card): Decision => ({ card, request: r, asked: newest?.text, tells, began, ours: newest?.ours, check: card.kind === "sendAnswer" ? w.check : undefined, topic: w.topic }));
    // Whoever writes themselves goes on with that when the agent's answer comes, and is told so.
    const mine = own && l.length === 1 && l[0]!.card.kind === "sendAnswer" && unsent.get(`r${r.id}`);
    if (mine || (!l.length && (own || r.state === "you" || (r.call && r.state === "working")))) return [{ card: { id: 0, kind: "bare", title: r.gist, input: {}, ref: `request/${r.id}`, rank: 0, state: "open", at: r.lastAt }, request: r, asked: newest?.text, tells, began, ours: newest?.ours } as Decision];
    return l;
  });
  const ready = $derived(w?.cards.find((c) => c.kind === "sendAnswer" && c.state !== "timed"));
  const passed = $derived(own && ready && unsent.get(`r${id}`) ? { says: t("Meine Antwort liegt jetzt auch bereit.", "My answer is ready now, too."), text: (ready.input as { text?: string }).text, card: `c${ready.id}` } : undefined);
  // What an answer that is out still has someone do.
  const todos = $derived(w && r ? w.cards.filter((c) => c.ref?.startsWith("todo/")).map((card): Decision => ({ card, request: r })) : []);
  $effect(() => {
    if (r) talk.ref = `request/${r.id}`;
    return () => (talk.ref = "");
  });
  /** The keyboard waits at the way on, unless one is somewhere else by then. */
  const here = (a: HTMLElement) => void (document.activeElement === document.body || document.activeElement?.closest("article, main[tabindex]") ? a.focus({ preventScroll: true }) : 0);
  let quoted = $state<number[]>([]), dated = $state(false);
  const doing = new Doing();
  const change = (x: Omit<Parameters<typeof api.changeRequest>[0], "request">, did = "") =>
    doing.do(async () => {
      await api.changeRequest({ request: id, ...x });
      if (did) tell(did, { undo: true });
      await whole.again();
    });
  const cust = (x: Omit<Parameters<typeof api.changeCustomer>[0], "customer">) => api.changeCustomer({ customer: c!.id, ...x }).then(() => ((edits = ""), tell(t("Gemerkt.", "Kept in mind."), { undo: true }), whole.again()), wrong);
  /** What of them one is changing. Nobody has to know another place for it. */
  let edits = $state<"" | "name" | "email" | "phone">("");
  const address = (email: string) => email.trim() && doing.do(async () => (await api.changeAddress({ customer: c!.id, email: email.trim() }), (edits = ""), tell(t("Antworten gehen jetzt dorthin.", "Answers go there now."), { undo: true }), await whole.again()));
  const recall = (m: Message) => doing.do(async () => (await api.recallAnswer({ message: m.id }), tell(t("Zurückgeholt.", "Recalled.")), await whole.again()));
  const close = (aside: boolean) => doing.do(async () => (await api.closeRequest({ request: id, aside }), tell(aside ? t("Beiseitegelegt.", "Set aside.") : t("Abgeschlossen.", "Closed."), { undo: true }), await whole.again()));
  const open = () => doing.do(async () => (await api.reopenRequest({ request: id }), await whole.again()));
  let sure = $state(false), joining = $state(false);
  // A number that was joined to another leads there.
  $effect(() => {
    if (r && r.id !== id) void go(`/requests/${r.id}`, true);
  });
  // What waits for us is the likeliest.
  const near = $derived(w?.others.toSorted((a, b) => +!!b.waitsSince - +!!a.waitsSince).slice(0, 8) ?? []);
  const came = $derived([...new Set(w?.messages.map((m) => m.came ?? 0).filter(Boolean))]);
  // Everything about them in one file: for them, when they ask what we know.
  const collect = () => doing.do(async () => (await copyOf(`customer/${c!.id}`), tell(t("Liegt bei deinen Downloads. Sieh es durch, bevor du es weitergibst.", "It is in your downloads. Look through it before you hand it on."))));
  // Kept as one types: the answer may come meanwhile, and its card goes on with these words.
  $effect(() => {
    if (words.trim()) unsent.put(`note/${id}`, { text: words });
    else untrack(() => unsent.get(`note/${id}`) && !cards.length && unsent.drop(`note/${id}`));
  });
  const say = () =>
    doing.do(async () => {
      await api.tellAgent({ request: id, text: words.trim() });
      words = "";
      unsent.drop(`note/${id}`);
      await whole.again();
    });
  const items = $derived<Item[]>(
    r
      ? [
          ...(r.state === "done" || r.state === "aside" ? [{ label: t("Wieder öffnen", "Open again"), press: open }] : [{ label: t("Abschließen", "Close"), press: () => close(false) }, ...(begun ? [] : [{ label: t("Ist keine Anfrage", "Is no request"), press: () => close(true) }])]),
          ...(w?.others.length ? [{ label: t("Mit einer anderen zusammenlegen", "Join with another one"), press: () => (joining = true) }] : []),
          ...came.map((n) => ({ label: t(`Anfrage ${n} wieder trennen`, `Part request ${n} again`), press: () => void doing.do(async () => (await part(n), await whole.again())) })),
          "-",
          { label: t("Auskunft: alles, was wir gespeichert haben", "All we hold about them, as a file"), press: collect },
          { label: t(`Alles über ${first(r.name)} löschen`, `Delete everything about ${first(r.name)}`), bad: true, press: () => (sure = true) },
        ]
      : [],
  );
  const by = (m: Message) => (m.dir === "told" ? [m.byName, m.who?.name !== m.byName && m.who?.name].filter(Boolean).join(", ") : m.dir === "called" ? t(m.via === "missed" ? `${m.byName || "Jemand von euch"} hat angerufen, niemand ging ran` : `${m.byName || "Jemand von euch"} hat angerufen`, m.via === "missed" ? `${m.byName || "One of you"} called, nobody answered` : `${m.byName || "One of you"} called`) : m.dir === "in" && m.notedBy ? (m.byName && m.byName !== r?.name && /^[^@\d]+$/.test(m.byName) ? t(`${m.byName} am Telefon, notiert von ${m.notedBy}`, `${m.byName} on the phone, noted by ${m.notedBy}`) : t(`Anruf, notiert von ${m.notedBy}`, `A call, noted by ${m.notedBy}`)) : m.dir === "asked" ? t(`${m.byName || "Jemand von euch"} an ${m.who?.name || m.who?.address}`, `${m.byName || "One of you"} to ${m.who?.name || m.who?.address}`) : m.dir === "in" ? (r?.name ?? "") : m.author === "agent" ? m.dir === "note" ? t("Notiz von mir", "A note from me") : t("Von mir, allein beantwortet", "From me, answered alone") : (m.byName || t("Jemand von euch", "One of you")) + (m.via === "talk" ? t(", im Gespräch mit mir", ", in a talk with me") : ""));
  const said = $derived(w?.messages.findLast((m) => ["in", "out", "called"].includes(m.dir))?.dir === "called" ? ["Besprochen", "Talked through"] : ["Beantwortet", "Answered"]);
  const status = $derived(
    !r ? "" : r.call && (r.state === "you" || r.state === "working") && !r.later ? t(`Wartet auf einen Anruf${r.ownerName ? ` von ${first(r.ownerName)}` : ""}${r.dueAt ? `, ${day(r.dueAt)}` : ""}.`, `Waiting for a call${r.ownerName ? ` from ${first(r.ownerName)}` : ""}${r.dueAt ? `, ${day(r.dueAt)}` : ""}.`) : r.state === "working" && !r.later ? begun ? t("Ich schreibe gerade die Nachricht.", "I am writing the message.") : t("Ich schreibe gerade die Antwort.", "I am writing the answer.") : r.later ? `${backAt(r.later)}.` : r.state === "you" && begun ? (w?.cards.some((c) => c.kind === "sendAnswer") ? t("Liegt bereit und geht mit deinem Ja raus.", "Lies ready and leaves with your yes.") : t("Noch nicht verschickt.", "Not sent yet.")) : r.state === "you" ? t(`Wartet seit ${spanOf(r.waitsSince || r.lastAt)} auf uns.`, `Waiting for us for ${spanOf(r.waitsSince || r.lastAt)}.`) : r.state === "waiting" ? (r.asks ? t(`Wartet auf Antwort von ${r.asks}. Kommt bis ${day(r.dueAt ?? "")} nichts, melde ich mich.`, `Waiting for an answer from ${r.asks}. If nothing comes by ${day(r.dueAt ?? "")}, I will say so.`) : r.dueAt ? t(`${said[0]}. Ich melde mich ${onDay(r.dueAt)} wieder: ${r.dueWhy || "Zusage"}.`, `${said[1]}. I come back ${onDay(r.dueAt)}: ${r.dueWhy || "a promise"}.`) : begun ? t(`Verschickt. Schreibt ${first(r.name)} zurück, steht es hier.`, `Sent. When ${first(r.name)} writes back, it stands here.`) : t(`${said[0]}. ${first(r.name)} ist am Zug.`, `${said[1]}. It is ${first(r.name)}'s turn.`)) : r.state === "done" ? (r.happy > 0 ? t(`Erledigt. ${first(r.name)} sagt, es hat geholfen.`, `Done. ${first(r.name)} says it helped.`) : t("Erledigt.", "Done.")) : t(`Beiseitegelegt${r.why ? `: ${r.why}` : "."}`, `Set aside${r.why ? `: ${r.why}` : "."}`),
  );
  let clock = $state(Date.now());
  $effect(() => {
    if (!w?.messages.some((m) => m.state === "leaving")) return;
    const i = setInterval(() => (clock = Date.now()), 1000);
    return () => clearInterval(i);
  });
  const leaves = (m: Message) => ((s) => (s > 0 && s < 90 ? t(`Geht in ${s} Sekunden raus.`, `Leaves in ${s} seconds.`) : t("Geht gleich raus.", "Leaves in a moment.")))(m.sendAt ? Math.round((Date.parse(m.sendAt) - clock) / 1000) : 0);
  const pending = $derived(w?.messages.findLast((m) => m.dir === "out")?.back);
  const how = $derived(!r ? "" : { mail: t("per Mail", "by mail"), page: t("über eure Seite", "through your page"), phone: t("am Telefon", "on the phone"), assistant: t("über einen Assistenten", "through an assistant"), us: t("von euch begonnen", "begun by you") }[r.channel] ?? "");
</script>

<div class="page">
  {#if whole.fault && !w}<section class="card"><Fault fault={whole.fault}><a class="b p" href="/requests">{t("Zu allen Anfragen", "To all requests")}</a></Fault></section>
  {:else if !w || !r || !c}<div class="wait" style:height="420px"></div>
  {:else}
    <header class="head">
      <p class="eyebrow">{t(`Anfrage ${r.id}`, `Request ${r.id}`)}, {how}</p>
      <div class="line"><h1 class="headline long">{r.gist || r.subject || t("Neue Anfrage", "New request")}</h1><Menu label={t("Mehr", "More")} {items}><Icon name="dots" size={16} /></Menu></div>
      <p class="lead">{r.state === "waiting" && pending?.again ? t(`Noch nicht angekommen. ${pending.says} Ich versuche es ${onDay(pending.again)} noch einmal.`, `Not there yet. ${pending.says} I try again ${onDay(pending.again)}.`) : status}</p>
    </header>
    <div class="cols">
      <div class="talk">
        <ol>
          {#each w.messages as m (m.id)}
            {#if m.dir === "between" && m.author === "rule"}
              <li class="note"><p class="small mute">{day(m.at)}, {time(m.at)}: {t("Bescheid gegeben, dass die Nachricht da ist und ein Mensch sie liest.", "Told them that their message is here and a person is reading it.")}{#if m.state === "failed"}{" "}<b class="bad">{t("Kam nicht an.", "Did not arrive.")}</b>{/if}</p></li>
            {:else}<li class={{ in: m.notedBy ? "note" : "theirs", told: "theirs", note: "note", handed: "note", called: "note" }[m.dir] ?? "ours"} class:agent={m.author === "agent"} class:outside={m.dir === "asked" || m.dir === "told"}>
              {#if m.dir !== "note" && m.dir !== "handed" && m.dir !== "called" && !m.notedBy}<span class="face">{#if m.author === "agent"}<Mascot mood="neutral" size={32} />{:else}<Avatar name={m.dir === "in" ? r.name : (m.dir === "told" && m.who?.name) || m.byName || "?"} company={m.dir === "told"} size={32} />{/if}</span>{/if}
              <div class="msg">
                <p class="by small"><b>{by(m)}</b> <span class="mute">{day(m.at)}, {time(m.at)}{#if m.dir === "between"}, {t("schon mal Bescheid gegeben", "word in the meantime")}{/if}{#if m.cc?.length}, {t("Kopie an", "copy to")} {m.cc.map((x) => x.name || x.address).join(", ")}{/if}{#if m.via === "doubt"}, {t("Absender nicht bestätigt", "sender not confirmed")}{:else if m.via === "junk"}, {t("lag im Spam-Ordner", "lay in the spam folder")}{/if}{#if m.came}, {t(`Anfrage ${m.came}`, `request ${m.came}`)}{/if}{#if m.dir === "told" || m.dir === "asked" || m.dir === "handed" || m.dir === "called"}, {t("seht nur ihr", "only you see it")}{/if}</span></p>
                <div class="bub">
                  {#if m.text}<Quote text={m.text} ours={m.ours} lang={r.lang} />{/if}
                  {#if m.dir === "note" && m.draft}<p class="mine">{m.draft}</p>{/if}
                  <Attached files={m.files ?? []} />
                  {#if m.lost?.length}<p class="small gone"><Icon name="info" size={14} />{t(`Nicht hier, liegt nur im Postfach: ${m.lost.join(", ")}`, `Not here, only in the mailbox: ${m.lost.join(", ")}`)}</p>{/if}
                  {#if quoted.includes(m.id)}<p class="quote">{[m.signature, m.quote, m.dir !== "note" && m.draft && t("Vorher stand da: ", "Before, it said: ") + m.draft, m.back?.raw && t("Der Mailserver sagt: ", "The mail server says: ") + m.back.raw].filter(Boolean).join("\n\n")}</p>{/if}
                </div>
                <p class="under small mute">
                  {#if m.state === "leaving"}<span>{m.sendAt && Date.now() - Date.parse(m.sendAt) > 120_000 ? t("Unser Mailserver nimmt sie gerade nicht an. Ich versuche es alle paar Minuten wieder.", "Our mail server does not take it right now. I try again every few minutes.") : leaves(m)}</span><button class="lk" onclick={() => recall(m)}>{t("Zurückholen", "Recall")}</button>
                  {:else if m.state === "failed"}<span class="lost"><b class="bad">{t("Kam nicht an.", "Did not arrive.")}</b> {m.back?.says}{#if m.back?.again}{" "}{t(`Ich versuche es ${onDay(m.back.again)} noch einmal.`, `I try again ${onDay(m.back.again)}.`)}{/if}</span>{/if}
                  {#if m.signature || m.quote || (m.draft && m.dir !== "note") || m.back?.raw}<button class="lk" onclick={() => (quoted = quoted.includes(m.id) ? quoted.filter((x) => x !== m.id) : [...quoted, m.id])}>{quoted.includes(m.id) ? t("Weniger", "Less") : m.dir === "called" ? t("Was bereitlag", "What lay ready") : m.draft ? t("Was geändert wurde", "What was changed") : t("Ganze Mail", "Whole mail")}</button>{/if}
                </p>
                {#if m.seen}<p class="under small mute">{m.seen > 0 ? t(`${first(m.seenBy || t("Jemand", "Someone"))} hat gegengelesen: passt.`, `${first(m.seenBy || "Someone")} read it over: it is right.`) : t(`${first(m.seenBy || t("Jemand", "Someone"))} hat gegengelesen: passt nicht.`, `${first(m.seenBy || "Someone")} read it over: it is not right.`)}</p>
                {:else if m.id === alone}<div class="over"><Judge message={m.id} name={r.name} small done={whole.again} /></div>{/if}
              </div>
            </li>{/if}
          {/each}
        </ol>
        {#each todos as d (d.card.id)}<section class="card ready"><Card {d} bare people={people.value?.people} next={w?.next} {gone} /></section>{/each}
        {#each cards as d (d.card.id)}
          <section class={["card", d.card.state !== "timed" && "ready"]}>{#if d.card.kind === "sendAnswer" && !(r.call && !r.later)}<p class="ct"><Mascot mood="neutral" size={24} />{d.card.state === "later" ? backAt(d.card.until ?? "") : d.card.state === "timed" ? t(`Geht ${onDay(d.card.until ?? "")} um ${time(d.card.until ?? "")} raus`, `Leaves ${onDay(d.card.until ?? "")} at ${time(d.card.until ?? "")}`) : w.check?.back ? t(`Das kam bei ${first(r.name)} noch nicht an`, `${first(r.name)} has not received this yet`) : tells ? t("Das würde ich schreiben", "This is what I would write") : t("Das würde ich antworten", "This is what I would answer")}</p>{/if}<Card {d} people={people.value?.people} next={w?.next} bare write={pressed || (typing && !!words.trim())} passed={d.card.id ? undefined : passed} {gone} /></section>
        {:else}
          {#if settled && r.state !== "working"}
            {#if next}
              <a class="card next" href={next.request ? `/requests/${next.request.id}` : "/"} use:here><Avatar name={next.request!.name} size={44} /><span class="mid"><small class="t2">{t("Als Nächstes", "Next")}</small><b class="t-title">{called(next)}</b><small class="t2">{next.request!.name}, {needs(next)}{#if next.request!.waitsSince}, {t(`wartet seit ${spanOf(next.request!.waitsSince)}`, `waiting for ${spanOf(next.request!.waitsSince)}`)}{/if}</small></span><Icon name="arrow" size={18} /></a>
            {:else}<p class="t2 last">{t("Das war der Letzte, der auf dich gewartet hat.", "That was the last one waiting for you.")}</p>{/if}
          {/if}
          {#if r.state === "working"}<section class="card row2"><Mascot mood="think" size={44} /><p class="t2">{t("Ich lese nach und schreibe. Das dauert meist unter einer Minute, und du musst nicht warten.", "I am looking things up and writing. It usually takes less than a minute, and you need not wait.")}</p></section>{/if}
          {#if r.maybe}<p class="offer"><span>{t(`${first(r.name)} hat dazu wohl schon etwas offen: `, `${first(r.name)} seems to have this open already: `)}<a class="lk" href="/requests/{r.maybe}">{r.maybeGist}</a></span><button class="b sm" disabled={doing.now} onclick={() => doing.do(async () => (await join(r.id, r.maybe!), await whole.again()))}>{t("Zusammenlegen", "Join them")}</button></p>{/if}
          {#if ringing}<section class="card"><Ring {r} missed done={() => (ringing = false, void whole.again())} cancel={() => (ringing = false)} /></section>
          {:else}
            <form class="say" onsubmit={(e) => (e.preventDefault(), words.trim() && void say())}>
              <input class="in" bind:value={words} onfocus={() => (typing = true)} onblur={(e) => (typing = !e.currentTarget.isConnected)} placeholder={r.state === "working" ? t("Was soll ich dazu wissen?", "What should I know about it?") : t(`Was soll ich ${first(r.name)} noch schreiben?`, `What else should I write to ${first(r.name)}?`)} aria-label={t("Was soll ich schreiben?", "What should I write?")} />
              <button class="b p l" disabled={!words.trim() || doing.now}>{r.state === "working" ? t("Sagen", "Tell") : t("Schreib das", "Write that")}</button>
              {#if r.email}<button type="button" class="b l" onclick={write}>{t("Selbst schreiben", "Write it myself")}</button>{/if}
              <button type="button" class="b l" onclick={() => (ringing = true)}>{t("Ich habe angerufen", "I called them")}</button>
            </form>
          {/if}
        {/each}
      </div>
      <aside class="stack">
        <section class="card">
          <h2 class="ct"><Icon name="sliders" />{t("Diese Anfrage", "This request")}</h2>
          <div class="set">
            <label><span>{t("Thema", "Topic")}</span><select value={r.topic ?? 0} onchange={(e) => change({ topic: Number(e.currentTarget.value) }, t("Umgehängt.", "Moved."))}><option value={0} disabled>{t("Noch keins", "None yet")}</option>{#each topics.value?.topics ?? [] as x (x.id)}<option value={x.id}>{x.title}</option>{/each}</select></label>
            <label><span>{t("Kümmert sich", "Taken by")}</span><select value={r.owner ?? ""} onchange={(e) => change({ owner: e.currentTarget.value })}><option value="">{t("Alle", "Everyone")}</option>{#each people.value?.people ?? [] as p (p.sub)}<option value={p.sub}>{p.sub === me.person.sub ? t("Ich", "Me") : p.name}</option>{/each}</select></label>
            <label><span>{t("Eilig", "Urgent")}</span><select value={r.urgent} onchange={(e) => change({ urgent: Number(e.currentTarget.value) })}>{#each [t("Nein", "No"), t("Bald", "Soon"), t("Sofort", "Now")] as l, i (i)}<option value={i}>{l}</option>{/each}</select></label>
            {#if r.urgentWhy}<p class="small t2">{r.urgentWhy}</p>{/if}
            <label><span>{t("Kommt wieder", "Comes back")}</span>{#if r.dueAt || dated}<input type="date" value={r.dueAt?.slice(0, 10) ?? ""} onchange={(e) => change({ due: e.currentTarget.value })} />{:else}<button class="lk" onclick={() => (dated = true)}>{t("Tag wählen", "Pick a day")}</button>{/if}</label>
          </div>
        </section>
        <section class="card who">
          <div class="p"><Avatar name={c.name || c.email || "?"} company={!c.name && !!c.company} size={52} /><div><h2 class="t-title">{#each (c.name || c.email || c.phone || r.name).split("@") as x, i (i)}{#if i}@<wbr />{/if}{x}{/each}</h2>{#if c.company}<p class="t2 small">{c.company}</p>{/if}</div></div>
          <dl>
            {#snippet put(what: "name" | "email" | "phone", type: string, none: string, label: string, save: (x: string) => unknown)}<input class="bare" {type} autocomplete="off" value={c[what] ?? ""} placeholder={none} aria-label={label} onchange={(e) => e.currentTarget.value.trim() && save(e.currentTarget.value.trim())} onkeydown={(e) => (e.key === "Enter" ? e.currentTarget.blur() : e.key === "Escape" && (edits = ""))} onblur={(e) => e.currentTarget.value.trim() === (c[what] ?? "") && (edits = "")} {@attach (n: HTMLInputElement) => void (edits === what && (n.focus(), n.select()))} />{/snippet}
            {#snippet alter(what: "name" | "email" | "phone", label: string)}<button class="lk edit" aria-label={label} onclick={() => (edits = what)}>{t("Ändern", "Change")}</button>{/snippet}
            <div><dt>{t("Name", "Name")}</dt><dd>{#if c.name && edits !== "name"}{c.name} {@render alter("name", t("Name ändern", "Change the name"))}{:else}{@render put("name", "text", t("Noch keiner", "None yet"), t("Name", "Name"), (name) => cust({ name }))}{/if}</dd></div>
            {#if c.lang && c.lang !== me.more.lang}<div><dt>{t("Schreibt", "Writes")}</dt><dd>{tongue(c.lang)}</dd></div>{/if}
            <div><dt>{t("E-Mail", "Email")}</dt><dd>{#if c.email && edits !== "email"}<a class="lk" href="mailto:{c.email}">{c.email}</a> {@render alter("email", t("Mailadresse ändern", "Change the mail address"))}{#if typed}<small class="t2 typed">{t("Auf eurer Seite eingetippt, nicht bestätigt. Schreib nichts Persönliches, bevor du sicher bist.", "Typed on your page, not confirmed. Write nothing personal before you are sure.")}</small>{/if}{:else}{@render put("email", "email", t("Noch keine", "None yet"), t("Mailadresse, an die Antworten gehen", "Mail address answers go to"), address)}{/if}</dd></div>
            <div><dt>{t("Telefon", "Phone")}</dt><dd>{#if c.phone && edits !== "phone"}<a class="lk" href="tel:{c.phone}">{c.phone}</a> {@render alter("phone", t("Nummer ändern", "Change the number"))}{:else}{@render put("phone", "tel", t("Noch keins", "None yet"), t("Telefon", "Phone"), (phone) => cust({ phone }))}{/if}</dd></div>
            {#if r.channel === "phone" && r.phone && r.phone !== c.phone}<div><dt>{t("Diesmal von", "This time from")}</dt><dd><a class="lk" href="tel:{r.phone}">{r.phone}</a></dd></div>{/if}
          </dl>
          <label class="field"><span>{t("Gut zu wissen (sieht nur ihr)", "Good to know (only you see it)")}</span><textarea value={c.note ?? ""} placeholder={t("Mag es kurz, kommt seit Jahren", "Likes it short, has come for years")} onchange={(e) => cust({ note: e.currentTarget.value })}></textarea></label>
        </section>
        {#if w.others.length}
          <section class="card">
            <h2 class="ct"><Icon name="clock" />{t("Früher gefragt", "Asked before")}</h2>
            <ul class="rows">{#each w.others.slice(0, 6) as o (o.id)}<li><a class="row" href="/requests/{o.id}"><span class="mid"><span class="cut b1">{o.gist || o.subject}</span><small class="mute">{ago(o.at)}</small></span></a></li>{/each}</ul>
          </section>
        {/if}
      </aside>
    </div>
  {/if}
</div>

{#if joining && r}
  <Sheet title={t("Was gehört dazu?", "What belongs to this?")} onclose={() => (joining = false)}>
    <p class="t2">{t(`Daraus wird ein Gespräch, und ${first(r.name)} bekommt eine Antwort auf beides.`, `They become one conversation, and ${first(r.name)} gets one answer to both.`)}</p>
    <ul class="rows near">{#each near as o (o.id)}<li><button class="row" disabled={doing.now} onclick={() => doing.do(async () => (await join(r.id, o.id), (joining = false), await whole.again()))}><span class="mid"><span class="cut b1">{o.gist || o.subject}</span><small class="mute">{t("Anfrage", "Request")} {o.id}, {ago(o.at)}{o.waitsSince ? t(", wartet auf uns", ", waiting for us") : ""}</small></span></button></li>{/each}</ul>
    {#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}
  </Sheet>
{/if}

{#if sure && r && c}<Erase customer={c.id} name={r.name} onclose={() => (sure = false)} ongone={() => go("/requests")} />{/if}

<style>
  .near {
    margin-top: var(--s3);
  }
  .offer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  /* What a colleague had begun to write, as they gave it to the agent. */
  .mine {
    margin-top: 10px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    text-align: left;
    white-space: pre-line;
  }
  .line {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 320px;
    gap: var(--s6);
    align-items: start;
  }
  .talk {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s5);
  }
  ol {
    display: grid;
    gap: var(--s5);
  }
  li:is(.theirs, .ours) {
    display: flex;
    gap: 12px;
    min-height: 0;
    padding: 0;
    background: none;
  }
  li.ours {
    flex-direction: row-reverse;
  }
  .face {
    flex: none;
    margin-top: 22px;
  }
  .msg {
    min-width: 0;
    max-width: 640px;
  }
  .by {
    margin-bottom: 6px;
    padding: 0 4px;
  }
  .ours .by {
    text-align: right;
  }
  .by b {
    font-weight: 600;
  }
  .bub {
    padding: 14px 18px;
    border-radius: 6px 20px 20px 20px;
    background: var(--field);
    line-height: 1.55;
  }
  .ours .bub {
    border-radius: 20px 6px 20px 20px;
    background: var(--ink);
    color: var(--bg-page);
  }
  .ours.agent .bub {
    background: var(--shade);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  /* Between us and someone outside: the customer sees none of it. */
  .outside .bub {
    background: none;
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .note {
    justify-self: center;
    max-width: 560px;
    color: var(--t2);
    text-align: center;
  }
  .note .bub {
    padding: 0;
    background: none;
  }
  .gone {
    display: flex;
    gap: 8px;
    margin-top: 8px;
    opacity: 0.75;
  }
  .gone :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .quote {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .quote {
    margin-top: 12px;
    padding-top: 12px;
    border-top: 1px solid var(--hl3);
    opacity: 0.75;
    font-size: var(--t-sm);
  }
  .under {
    display: flex;
    gap: 12px;
    padding: 6px 4px 0;
  }
  .ours .under {
    justify-content: flex-end;
  }
  .over {
    display: grid;
    justify-content: end;
    margin-top: 10px;
  }
  .under:empty {
    display: none;
  }
  .under .lk {
    white-space: nowrap;
  }
  .lost {
    max-width: 52ch;
    overflow-wrap: anywhere;
  }
  .bad {
    font-weight: 600;
    color: var(--bad-ink);
  }
  .next {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .next .mid {
    display: grid;
    flex: 1;
    gap: 2px;
    min-width: 0;
  }
  .next > :global(svg:last-child) {
    flex: none;
    color: var(--mute);
  }
  .row2 {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .say {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .say .in {
    flex: 1 1 260px;
    min-height: 44px;
  }
  .say .b {
    height: 44px;
  }
  .who {
    display: grid;
    gap: 18px;
  }
  .p {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .p > div {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  dl {
    display: grid;
    gap: 10px;
  }
  dt {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  dd {
    overflow-wrap: anywhere;
  }
  .edit {
    margin-left: 6px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .typed {
    display: block;
    margin-top: 2px;
    line-height: 1.4;
  }
  .bare {
    width: 100%;
    padding: 2px 0;
    border: 0;
    border-bottom: 1px solid var(--edge);
    background: none;
  }
  .set {
    display: grid;
  }
  .set label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: 44px;
  }
  .set span {
    flex: none;
    color: var(--t2);
  }
  .set .lk {
    text-align: right;
  }
  .set :is(select, input) {
    min-width: 0;
    flex: 0 1 168px;
    min-height: 32px;
    padding: 4px 10px;
    border: 0;
    border-radius: 10px;
    background: none;
    box-shadow: inset 0 0 0 1px var(--edge);
    color: var(--ink);
    font: inherit;
    font-weight: 500;
    cursor: pointer;
  }
  .set select {
    appearance: none;
    padding-right: 24px;
    background: no-repeat right 6px center / 12px url("/caret.svg");
  }
  .set :is(select, input):hover {
    background-color: var(--field);
  }
  .set p {
    padding-bottom: 10px;
    text-align: right;
  }
  .b1 {
    display: block;
    font-weight: 500;
  }
  @media (max-width: 1080px) {
    .cols {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .face {
      display: none;
    }
  }
</style>

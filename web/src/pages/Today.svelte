<script lang="ts">
  // What needs a person, one thing at a time, and what was done without them.
  import { ago, at, call, data, day, daysTo, Doing, more, moves, num, t, tell, undo, when, type Data, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Proposal from "@cell/app/Proposal.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick, untrack } from "svelte";
  import { MediaQuery } from "svelte/reactivity";
  import { api, called, first, keyOf as key, many, needs, over, signs, since, span, spanOf, unproved, type Decision, type Passed, type Today } from "../api.ts";
  import { heard, want, wanted } from "../back.ts";
  import Bars from "../Bars.svelte";
  import Begin from "../Begin.svelte";
  import Call from "../Call.svelte";
  import Card from "../Decision.svelte";
  import Drafts from "../Drafts.svelte";
  import { hidden } from "../End.svelte";
  import First from "../First.svelte";
  import Holds from "../Holds.svelte";
  import Judge from "../Judge.svelte";
  import { unsent } from "../kept.ts";
  import { keys } from "../keys.svelte.ts";
  import Next from "../Next.svelte";
  import Quote from "../Quote.svelte";

  let { me, today }: { me: Me; today: Data<Today> } = $props();
  const people = data(() => call<{ people: { sub: string; name: string }[] }>("listPeople"), ["kit_person"]);
  const v = $derived(today.value);
  let deck = $state<HTMLElement>();
  const phone = new MediaQuery("max-width: 720px"), wide = new MediaQuery("min-width: 1120px");
  /** Settled here just now, and whether the customer has their answer with it. */
  let gone = $state<Record<string, boolean>>({});
  // Which one lies open stands in the browser's history: the way back leads to it.
  let picked = $state(String(history.state?.card ?? at.query.get("card") ?? ""));
  // It lies open until it is settled or one goes on to another, whatever comes in meanwhile: held is how it
  // was last seen, spot where in the list it stood.
  let held = $state.raw<Decision>(), spot = 0, passed = $state.raw<Passed>();
  // Who came in since one looks stands on top, marked until one has been there.
  let came = $state<string[]>([]), unseen = $state<string[]>([]);
  const open = $derived((v?.decisions ?? []).filter((d) => !(key(d) in gone)));
  const all = $derived.by(() => {
    const l = [...came.flatMap((k) => open.find((d) => key(d) === k) ?? []), ...open.filter((d) => !came.includes(key(d)))];
    if (held && key(held) === picked && !(picked in gone) && !l.some((d) => key(d) === picked)) l.splice(Math.min(untrack(() => spot), l.length), 0, held);
    return passed?.card ? l.filter((d) => key(d) !== passed!.card) : l; // the same request, once
  });
  const now = $derived(all.find((d) => key(d) === picked) ?? all[0]);
  const nowKey = $derived(now && key(now));
  const left = $derived(all.length + (v?.more ?? 0));
  // The agent is still at these, and they need nobody. They come last, for whoever would rather do it themselves.
  const quiet = (d: Decision) => d.card.kind === "bare" && d.request?.state === "working" && (d.card.rank ?? 0) <= 10;
  const need = $derived(Math.max(0, (v?.needs ?? 0) - (v?.decisions ?? []).filter((d) => key(d) in gone && !quiet(d)).length));
  $effect(() => {
    if (!now) return;
    if (open.includes(now)) (held = now), (spot = all.indexOf(now)), (passed = undefined);
    picked = nowKey!;
    unseen = untrack(() => (unseen.includes(nowKey!) ? unseen.filter((k) => k !== nowKey) : unseen));
    history.replaceState({ ...history.state, card: nowKey }, "");
  });
  // Led here to one that is too new for the list we have: it opens as soon as it is there.
  const seek = (k: string) => k && !untrack(() => v?.decisions.some((d) => key(d) === k)) && want((d) => key(d) === k);
  let led = at.query;
  untrack(() => seek(picked));
  $effect(() => {
    if (led === at.query) return;
    led = at.query;
    picked = led.get("card") ?? "";
    seek(picked);
  });

  const known = new Set<string>(), mine = new Set<string>();
  let newest = "";
  $effect(() => {
    if (!v) return;
    const l = v.decisions, keys = l.map(key);
    untrack(() => {
      const more = known.size || newest ? l.filter((d) => !known.has(key(d)) && d.card.at >= newest && !(d.request && known.has(`r${d.request.id}`)) && !quiet(d)).map(key) : [];
      if (more.length) (came = [...more, ...came.filter((k) => keys.includes(k))]), (unseen = [...unseen.filter((k) => keys.includes(k)), ...more]);
      for (const k of keys) known.add(k);
      newest = l.reduce((x, d) => (d.card.at > x ? d.card.at : x), newest);
      // What is settled stays away until the list knows it too.
      for (const k in gone) if (!keys.includes(k)) delete gone[k];
      // What one took back, one wants to see again, unless one is writing something else by now.
      const back = wanted(l) ?? l.find((d) => mine.has(key(d)) && !(key(d) in gone));
      if (!back) return;
      mine.delete(key(back));
      delete gone[key(back)]; // taken back faster than the list could know that it was settled
      unseen = unseen.filter((k) => k !== key(back));
      if (!unsent.get(picked)) picked = key(back);
    });
  });

  // Somebody else took the one that lies open, or it only slid beyond the end of the list. Whoever has typed
  // nothing goes on to the next, with a line that says why; else the text stays, and what happened stands above it.
  let asked = "";
  $effect(() => {
    const d = held;
    if (!v || !d || key(d) !== picked || picked in gone || v.decisions.some((x) => key(x) === picked)) return;
    const k = picked, filled = d.card.id ? undefined : v.decisions.find((x) => x.card.id && x.request?.id === d.request?.id && !x.card.ref?.startsWith("todo/"));
    untrack(() => {
      // What it was still writing is there now: the same card fills up, unless somebody is writing on it.
      if (filled) {
        const busy = unsent.get(k) || (deck?.contains(document.activeElement) && document.activeElement?.matches("input, textarea"));
        if (busy) passed = { says: filled.card.kind === "sendAnswer" ? t("Meine Antwort liegt jetzt auch bereit.", "My answer is ready now, too.") : t("Ich habe jetzt eine Frage dazu.", "I have a question about it now."), text: (filled.card.input as { text?: string }).text, card: key(filled) };
        else (held = undefined), (picked = key(filled));
        return;
      }
      if (asked === k) return;
      asked = k;
      void what(d).then((x) => {
        asked = "";
        if (!x || k !== picked || v?.decisions.some((x) => key(x) === k)) return;
        if (unsent.get(k)) return void (passed = x);
        heard(x.says);
        go(k);
      }, () => (asked = ""));
    });
  });
  /** What became of it without us; nothing: it is still open. */
  async function what(d: Decision): Promise<Passed | undefined> {
    const name = (sub?: string) => first(people.value?.people.find((p) => p.sub === sub)?.name ?? "");
    if (!d.request) {
      const p = await call<{ state: string; decidedBy?: string }>("getProposal", { id: d.card.id });
      return p.state === "open" || p.state === "failed" ? undefined : { says: name(p.decidedBy) ? t(`${name(p.decidedBy)} hat das gerade entschieden.`, `${name(p.decidedBy)} has just decided this.`) : t("Das hat sich gerade erledigt.", "This has just been settled.") };
    }
    const w = await api.getRequest({ request: d.request.id }), who = first(d.request.name), r = w.request;
    const card = w.cards.find((c) => (d.card.id ? c.id === d.card.id : !c.ref?.startsWith("todo/")));
    if (d.card.id ? card && card.state !== "later" && card.state !== "timed" : !card && r.state === "you" && (!r.owner || r.owner === me.person.sub)) return;
    const since = w.messages.filter((m) => m.at > (d.card.id ? d.card.at : r.waitsSince || d.card.at)), out = since.findLast((m) => m.dir === "out"), by = out?.author === "agent" ? t("Ich habe", "I have") : out?.byName === me.person.name ? t("Du hast", "You have") : t(`${first(out?.byName || t("Jemand", "Someone"))} hat`, `${first(out?.byName || "Someone")} has`);
    if (out) return { says: t(`${by} ${who} gerade geantwortet.`, `${by} just answered ${who}.`), text: out.text };
    if (card?.state === "later" || card?.state === "timed") return { says: t(`Das hat gerade jemand auf ${day(card.until!)} gelegt.`, `Someone has just put this off until ${day(card.until!)}.`) };
    if (since.some((m) => m.dir === "in")) return { says: t(`${who} hat gerade noch einmal geschrieben. Ich lese es und schreibe die Antwort neu.`, `${who} has just written again. I am reading it and write the answer anew.`) };
    if (r.owner && r.owner !== me.person.sub) return { says: t(`Das liegt jetzt bei ${first(r.ownerName ?? "")}.`, `${first(r.ownerName ?? "")} has this now.`) };
    if (r.state === "done" || r.state === "aside") return { says: t("Die Anfrage ist inzwischen abgeschlossen.", "The request has been closed meanwhile.") };
    return { says: t(`Ich schreibe die Antwort an ${who} gerade neu.`, `I am writing the answer to ${who} anew.`) };
  }

  // Led here to one of them (/?card=c12), the list shows where it stands.
  function reach(list: HTMLElement) {
    const on = list.querySelector<HTMLElement>('[aria-current="true"]');
    if (on) list.scrollTop += Math.max(0, on.getBoundingClientRect().bottom - list.getBoundingClientRect().bottom + 24);
  }
  /** The page scrolls so that this card begins below the bar at the latest, and what is read before a yes lies on the
   *  screen as far as it fits: no press only to read on. On a phone the yes stands below it, and one scrolls there anyway. */
  const bring = (still = false) => {
    const bar = document.querySelector(".who")?.getBoundingClientRect().bottom ?? 0, top = deck?.getBoundingClientRect().top ?? 0;
    const below = (what: string, room: number) => Math.ceil((deck?.querySelector(what)?.getBoundingClientRect().bottom ?? -room) + room - innerHeight);
    const by = top < bar ? top - bar - 16 : phone.current ? 0 : Math.min(Math.max(below("[data-end]", hidden()), below(".acts:not(.bar)", 16)), top - bar - 16);
    if (top < bar || by > 0) scrollBy({ top: by, behavior: moves() && !still ? "smooth" : "auto" });
  };
  // The first one, too, before anybody has seen the page.
  let opened = false;
  $effect(() => {
    if (opened || !deck) return;
    opened = true;
    if (!scrollY) void tick().then(() => bring(true));
  });
  /** Who presses one with the keyboard is taken there and hears which it is. A mouse goes there by itself, and the arrows stay in the row. */
  const pick = (k: string, byKeys = false) => ((passed = undefined), (picked = k), void tick().then(() => (byKeys && deck?.querySelector("article")?.focus({ preventScroll: true }), bring())));
  /** On from this one to the next. */
  function go(k: string) {
    const i = all.findIndex((d) => key(d) === k), next = open.find((d) => key(d) === passed?.card) ?? all[i + 1] ?? all.find((d) => key(d) !== k);
    const inside = !document.activeElement || document.activeElement === document.body || deck?.contains(document.activeElement);
    held = passed = undefined;
    came = came.filter((x) => x !== k);
    picked = next ? key(next) : "";
    void tick().then(() => {
      // Who works with the keyboard goes on with the next one.
      if (inside) deck?.querySelector("article")?.focus({ preventScroll: true });
      bring(); // a shorter card would leave one looking below it
    });
  }
  function settle(k: string, answered = false) {
    // The next one comes at once; the server's word follows.
    gone[k] = answered;
    if (answered && passed?.card) (gone[passed.card] = true), (passed = undefined);
    const d = v?.decisions.find((d) => key(d) === k);
    if (d?.card.id || d?.request?.state !== "working") mine.add(k); // one told the agent something: it goes on, and so does one
    go(k);
    void today.again();
    setTimeout(() => delete gone[k], 5000); // it is still open after all
  }

  let clock = $state(Date.now());
  $effect(() => {
    const i = setInterval(() => (clock = Date.now()), v?.leaving.length ? 1000 : 30000);
    return () => clearInterval(i);
  });
  const leaving = $derived((v?.leaving ?? []).filter((l) => +new Date(l.at) > clock - 5000));
  const until = (iso: string) => {
    const s = Math.max(0, Math.round((+new Date(iso) - clock) / 1000));
    return s >= 5400 ? when(iso) : s >= 90 ? t(`in ${Math.round(s / 60)} Min.`, `in ${Math.round(s / 60)} min`) : s > 0 ? t(`in ${s} s`, `in ${s} s`) : t("jetzt", "now");
  };
  const doing = new Doing();
  const recall = (l: Today["leaving"][number]) =>
    doing.do(async () => {
      want((d) => d.request?.id === l.request);
      if (l.card) await call("postponeProposal", { id: l.card, until: new Date().toISOString() });
      else await api.recallAnswer({ message: l.message });
      tell(t(`Zurückgeholt. ${first(l.name)} hat nichts bekommen.`, `Recalled. ${first(l.name)} got nothing.`));
      await today.again();
    });

  const hour = new Date().getHours();
  const hello = $derived(`${hour < 5 ? t("Gute Nacht", "Good night") : hour < 11 ? t("Guten Morgen", "Good morning") : hour < 18 ? t("Hallo", "Hello") : t("Guten Abend", "Good evening")}${me.person.name ? ", " + first(me.person.name) : ""}`);
  // The numbers go with the card, not a moment later.
  const waiting = $derived(Math.max(0, (v?.waiting ?? 0) - (v?.decisions ?? []).reduce((n, d) => n + (gone[key(d)] ? (d.same?.length ?? (d.request?.waitsSince ? 1 : 0)) : 0), 0)));
  const ready = $derived(all.filter((d) => d.card.kind === "sendAnswer" && !d.check?.missing).length);
  /** Nothing is connected: nobody can reach it, and it must not sound as if all ran. */
  const deaf = $derived(!!v && !v.boxes.length && !v.page);
  const reading = $derived(v?.boxes.find((b) => b.learned?.state === "reading"));
  const headline = $derived.by(() => {
    if (!v) return "";
    if (deaf && !left && !waiting) return t("Noch höre ich niemanden.", "I hear nobody yet.");
    if (!left) return waiting ? t("Ich kümmere mich gerade um alle, die warten.", "I am taking care of everyone who waits.") : t("Niemand wartet auf uns.", "Nobody is waiting for us.");
    const w = waiting, still = v.writing;
    if (need && still) return t(`${need === 1 ? "Ein Mensch braucht" : `${num(need)} Menschen brauchen`} dich. An ${still === 1 ? "einer Antwort" : `${num(still)}\u00a0Antworten`} schreibe ich noch.`, `${need === 1 ? "One person needs" : `${num(need)} people need`} you. I am still writing ${still === 1 ? "one answer" : `${num(still)}\u00a0answers`}.`);
    if (!need) return t(`An ${still === 1 ? "einer Antwort" : `${num(still)} Antworten`} schreibe ich noch. Du musst nicht warten.`, `I am still writing ${still === 1 ? "one answer" : `${num(still)} answers`}. You need not wait.`);
    if (!w && all.every((d) => d.card.kind === "report")) return t("Ich habe etwas für dich nachgesehen.", "I looked something up for you.");
    if (!w) return left === 1 ? t("Eine Sache möchte ich dich fragen.", "There is one thing I want to ask you.") : t(`${num(left)} Dinge möchte ich dich fragen.`, `There are ${num(left)} things I want to ask you.`);
    return t(`${w === 1 ? "Ein Mensch wartet" : `${num(w)} Menschen warten`}. ${ready ? (ready === 1 ? "Eine Antwort liegt" : `${num(ready)}\u00a0Antworten liegen`) + " bereit." : "Ich brauche dich."}`, `${w === 1 ? "One person is" : `${num(w)} people are`} waiting. ${ready ? (ready === 1 ? "One answer is" : `${num(ready)}\u00a0answers are`) + " ready." : "I need you."}`);
  });
  /** What the day came to, in one line: above when nobody waits, else beside what was answered. Above it would push away what one is reading. */
  const sum = $derived.by(() => {
    if (!v?.day.byUs) return v?.day.alone ? t(`Heute habe ich ${v.day.alone === 1 ? "eine Anfrage" : `${num(v.day.alone)} Anfragen`} schon allein beantwortet.`, `Today I already answered ${v.day.alone === 1 ? "one request" : `${num(v.day.alone)} requests`} by myself.`) : "";
    const n = v.day.alone + v.day.byUs, de = [v.day.alone && `${num(v.day.alone)} davon von mir allein`, v.day.phone && `${num(v.day.phone)}${v.day.alone ? "" : " davon"} am Telefon`], en = [v.day.alone && `${num(v.day.alone)} of them by me alone`, v.day.phone && `${num(v.day.phone)}${v.day.alone ? "" : " of them"} on the phone`];
    return t([`Heute ${n === 1 ? "ist eine Anfrage" : `sind ${num(n)} Anfragen`} beantwortet`, ...(n === 1 ? [] : de.filter(Boolean))].join(", ") + ".", [`${n === 1 ? "One request was" : `${num(n)} requests were`} answered today`, ...(n === 1 ? [] : en.filter(Boolean))].join(", ") + ".");
  });
  const lead = $derived.by(() => {
    if (!v) return "";
    const s: string[] = [];
    if (deaf) s.push(t("Kein Postfach ist verbunden, und eure Seite für Kunden ist zu. Ich sehe nur, was ihr selbst notiert.", "No mailbox is connected, and your page for customers is closed. I see only what you note down yourselves."));
    else if (!v.boxes.length) s.push(t("Kein Postfach ist verbunden: Ich höre nur, wer auf eurer Seite fragt.", "No mailbox is connected: I hear only who asks on your page."));
    if (waiting && v.longest && clock - +new Date(v.longest) > 6e5) s.push(t(`Am längsten wartet jemand seit ${spanOf(v.longest, clock)}.`, `The longest wait is ${spanOf(v.longest, clock)}.`));
    if (sum && !waiting) s.push(sum);
    else if (!left && !waiting && !deaf && !reading && !v.drafts && v.thinks && v.topics) s.push(t("Was hereinkommt, beantworte ich. Wenn ich dich brauche, steht es hier.", "I answer what comes in. When I need you, it stands here."));
    return s.join(" ");
  });
  // What we said we would do, in one line: late, today, tomorrow.
  const due = $derived.by(() => {
    const l = v?.due ?? [], n = [l.filter((d) => daysTo(d.day) < 0).length, l.filter((d) => daysTo(d.day) === 0).length, l.filter((d) => daysTo(d.day) > 0).length];
    return [n[0] && t(`${n[0]} überfällig`, `${n[0]} overdue`), n[1] && t(`${n[1]} für heute`, `${n[1]} for today`), n[2] && t(`${n[2]} für morgen`, `${n[2]} for tomorrow`)].filter(Boolean).join(", ");
  });
  const share = $derived(v && v.week.alone + v.week.byUs ? Math.round((100 * v.week.alone) / (v.week.alone + v.week.byUs)) : 0);
  // What people come for beside what waits: each is one press away, on the line of the greeting where
  // there is room, so that the answer below has it. On a phone it stands below what waits.
  let begun = $state<"" | "call" | "message" | "notice">("");
  const fresh = $derived(!!v && !v.boxes.length && !v.waiting && !v.decisions.length && !v.lately.length && !v.week.came);
</script>

{#snippet wishes()}
  <nav class="wish" aria-label={t("Was möchtest du tun?", "What would you like to do?")}>
    <button class="b" onclick={() => (begun = "call")}><Icon name="phone" size={16} />{t("Anruf notieren", "Note a call")}</button>
    <button class="b" onclick={() => (begun = "message")}><Icon name="write" size={16} />{t("Nachricht schreiben", "Write a message")}</button>
    <button class="b" onclick={() => (begun = "notice")}><Icon name="clock" size={16} />{t("Urlaub oder Verzögerung", "Closed or delayed")}</button>
  </nav>
{/snippet}
{#if begun === "call"}<Call onclose={() => (begun = "")} />
{:else if begun === "message"}<Begin onclose={() => (begun = "")} />
{:else if begun === "notice"}<Holds onclose={() => (begun = "")} />{/if}

{#if fresh}<First {me} drafts={v!.drafts} again={today.again} />
{:else}
  <div class="page">
    <header class="head">
      <div class="hi"><p class="eyebrow">{hello}</p>{#if v && wide.current}{@render wishes()}{/if}</div>
      {#if v}<h1 class="headline long">{headline}</h1>
        {#if lead || due}<p class="lead">{lead}{#if due}{" "}<a class="lk2" href="/requests?show=due">{t(`Zugesagt: ${due}`, `Promised: ${due}`)}</a>.{/if}</p>{/if}{:else if !today.fault}<div class="wait" style:height="56px" style:max-width="520px"></div>{/if}
    </header>
    {#if v && !wide.current && !(phone.current && now)}{@render wishes()}{/if}
    {#if today.fault && !v}<section class="card"><Fault fault={today.fault} again={today.again} /></section>{/if}
    {#each v?.boxes.filter((b) => b.fault) ?? [] as b (b.id)}
      <section class="card need"><Fault fault={{ message: b.fault!.error, code: b.fault!.code ?? "", detail: b.fault!.detail ?? "", next: b.fault!.next ?? "", raw: b.fault!.raw ?? "" }}><a class="b p" href="/settings">{t(`Zu ${b.address}`, `To ${b.address}`)}</a></Fault></section>
    {/each}
    {#if reading}
      <section class="card row2"><Mascot mood="think" size={44} /><div class="grow"><p class="t-title">{t("Ich lese, wie ihr bisher geantwortet habt.", "I am reading how you answered so far.")}</p><p class="t2">{t(`${num(reading.learned!.read)} von ${num(reading.learned!.of)} Antworten gelesen, ${num(reading.learned!.topics)} Themen gefunden.`, `${num(reading.learned!.read)} of ${num(reading.learned!.of)} answers read, ${num(reading.learned!.topics)} topics found.`)}</p><div class="bar"><i style:width="{Math.round((100 * reading.learned!.read) / Math.max(1, reading.learned!.of))}%"></i></div></div></section>
    {/if}

    {#if now}
      <div class="desk" class:one={all.length === 1}>
        <div class="deck" bind:this={deck} class:more={all.length > 1} class:most={all.length > 2}>
          <!-- The surface stays, only what lies on it changes. -->
          <section class="card top" class:ready={!!now.card.id}>
            {#key nowKey}{@const k = nowKey!}
              <div class="on-it">
                {#if now.card.kind === "report"}<Proposal p={now.card} again={() => settle(k)} />
                {:else}<Card d={now} people={people.value?.people} next={v?.next} {passed} gone={(answered) => settle(k, answered)} />{/if}
              </div>
            {/key}
          </section>
        </div>
        {#if all.length > 1}
          <aside aria-label={t("Der Reihe nach", "In order")}>
            <h2 class="ct">{t("Der Reihe nach", "In order")}<span class="end">{num(left)}</span><button type="button" class="kbd" title={t("Was die Tasten tun", "What the keys do")} aria-label={t("Was die Tasten tun", "What the keys do")} onclick={() => (keys.shown = true)}>?</button></h2>
            <ul class="queue" data-walk="cards" use:more={"y"} use:reach>
              {#each all as d (key(d))}
                <li>
                  <button class="row" class:on={d === now} aria-current={d === now} data-row onclick={(e) => pick(key(d), e.isTrusted && !e.detail)}>
                    {#if d.request}<Avatar name={d.request.name} size={32} />{:else}<span class="ic"><Icon name={signs[d.card.kind] ?? "ai"} size={16} /></span>{/if}
                    <span class="mid"><span class="two b1">{called(d)}</span><small class="cut"><span class:ask={unproved(d).length}>{!d.request && d.card.kind === "keep" && d.card.why ? d.card.why : needs((d === now && passed?.card && open.find((x) => key(x) === passed!.card)) || d)}</span>{#if d.request?.waitsSince}, {since(d.request.waitsSince, clock)}{/if}</small></span>
                    {#if unsent.get(key(d))}<span class="tag">{t("Entwurf", "Draft")}</span>{:else if unseen.includes(key(d))}<span class="tag new">{t("Neu", "New")}</span>{/if}
                    {#if d.request?.urgent || (d.card.kind === "bare" && d.request?.kinds?.includes("danger"))}<span class="hot" title={d.request.urgentWhy || t("Eilt", "Urgent")}></span>{/if}
                  </button>
                </li>
              {/each}
              {#if v?.more}<li><a class="row" href="/requests" data-row><span class="mid small t2">{t(`Noch ${v.more} mehr`, `${v.more} more`)}</span></a></li>{/if}
            </ul>
            {#if v?.drafts}<Drafts many={v.drafts} small />{/if}
          </aside>
        {/if}
      </div>
    {/if}

    {#if phone.current && now}{@render wishes()}{/if}
    {#if v && !reading}<Next {me} {v} again={today.again} />{/if}

    {#if leaving.length}
      <section class="card">
        <h2 class="ct"><Icon name="up" />{leaving.every((l) => l.card) ? t("Geht später raus", "Leaves later") : t("Geht gleich raus", "On its way out")}<span class="end small wide">{t("Noch kannst du es zurückholen", "You can still recall it")}</span></h2>
        <ul class="rows">
          {#each leaving as l (`${l.message}/${l.card ?? 0}`)}
            <li class="row">
              {#if l.byAgent}<Mascot mood="neutral" size={32} />{:else}<Avatar name={l.name} size={32} />{/if}
              <a class="mid" href="/requests/{l.request}"><span class="cut b1">{t(`An ${l.name}`, `To ${l.name}`)}</span><small class="cut">{l.gist}</small></a>
              <span class="small t2 tick">{until(l.at)}</span>
              <button class="b sm" disabled={doing.now} onclick={() => recall(l)}><Icon name="undo" size={14} />{t("Zurückholen", "Recall")}</button>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if v}
      <div class="grid2">
        {#if v.sample || v.lately.length || v.lessons.length || (v.drafts && all.length < 2)}<div class="stack">
          {#if v.sample}{@const x = v.sample}
            <section class="card sample">
              <h2 class="ct"><Icon name="eye" />{t("Liest du eine für mich gegen?", "Would you read one over for me?")}</h2>
              <p class="small t2">{x.why}</p>
              {#key x.message}
                <blockquote><p class="small mute"><a class="lk2" href="/requests/{x.request}">{x.name}</a>, {ago(x.at)}</p><Quote text={x.asked} ours={x.ours} lang={x.lang} cut={220} /></blockquote>
                <div class="said"><Quote text={x.text} ours={x.in} lang={x.lang} cut={420} /></div>
                <Judge message={x.message} name={x.name} done={today.again} />
              {/key}
            </section>
          {/if}
          {#if v.lately.length}
            <section class="card">
              <h2 class="ct"><Icon name="check" />{t("Zuletzt allein beantwortet", "Answered alone lately")}<a class="lk end small" href="/requests?show=alone">{t("Alle ansehen", "See all")}</a></h2>
              {#if sum && waiting}<p class="t2 sum">{sum}</p>{/if}
              <ul class="rows">
                {#each v.lately.slice(0, 6) as l, i (i)}
                  <li><a class="row" href="/requests/{l.request}"><Avatar name={l.name} size={32} /><span class="mid"><span class="cut b1">{l.gist}</span><small class="cut">{l.topic}, {ago(l.at)}</small></span>{#if l.happy > 0}<span class="tag"><Icon name="check" size={12} />{t("Hat geholfen", "Helped")}</span>{/if}</a></li>
                {/each}
              </ul>
              {#if v.aside}<p class="small mute foot">{t(`Seit gestern habe ich ${v.aside === 1 ? "eine Mail" : `${v.aside} Mails`} beiseitegelegt, Werbung und Automatisches.`, `Since yesterday I set aside ${v.aside === 1 ? "one mail" : `${v.aside} mails`}, ads and automatic ones.`)} <a class="lk" href="/requests?show=aside">{t("Ansehen", "See them")}</a></p>{/if}
            </section>
          {/if}
          {#if v.lessons.length}
            <section class="card">
              <h2 class="ct"><Icon name="book" />{t("Dazugelernt", "Learned")}</h2>
              <ul class="learn">
                {#each v.lessons.slice(0, 4) as l (l.id)}
                  <li><div><p>{l.what}</p><small class="mute">{l.byName ? t(`Von ${first(l.byName)}, `, `From ${first(l.byName)}, `) : ""}{ago(l.at)}, <a class="lk" href="/topics/{l.topic}">{t("ansehen", "see it")}</a></small></div>{#if l.act}<button class="b sm" onclick={() => undo(l.act!).then(() => today.again())}>{t("Vergessen", "Forget")}</button>{/if}</li>
                {/each}
              </ul>
            </section>
          {/if}
          {#if v.drafts && all.length < 2}<Drafts many={v.drafts} />{/if}
        </div>{/if}
        {#if v.days.some((d) => d.alone || d.byUs)}<section class="card">
          <h2 class="ct"><Icon name="ai" />{v.week.alone ? t("Ohne dich erledigt", "Done without you") : t("Gemeinsam beantwortet", "Answered together")}<span class="end">{t("7 Tage", "7 days")}</span></h2>
          <p class="t-num">{v.week.alone ? `${share} %` : num(v.week.byUs)}</p>
          <p class="t2 under">{#if !v.week.alone}{t("Ich schreibe, einer von euch liest. Was ich sicher kann, übernehme ich allein, sobald du es mir bei einem Thema erlaubst.", "I write, one of you reads. What I can do safely I take on alone, as soon as you allow me to in a topic.")}{:else}{t(`${num(v.week.alone)} von ${num(v.week.alone + v.week.byUs)} Antworten gab ich allein.`, `I gave ${num(v.week.alone)} of ${num(v.week.alone + v.week.byUs)} answers by myself.`)}{/if}{#if v.week.minutes >= 0}{" "}{t(`Die erste Antwort kommt meist nach ${span(v.week.minutes)}.`, `The first answer usually comes after ${span(v.week.minutes)}.`)}{/if}{#if v.week.served}{" "}{t(`${v.week.served === 1 ? "Ein Mensch fand" : `${num(v.week.served)} Menschen fanden`} die Antwort schon auf eurer Seite.`, `${v.week.served === 1 ? "One person" : `${num(v.week.served)} people`} found the answer on your page already.`)}{/if}{#if v.week.read}{" "}{over(v.week.read, v.week.wrong)}{/if}</p>
          {#if sum && waiting && !v.lately.length}<p class="t2 sum">{sum}</p>{/if}
          <Bars days={v.days} />
          <dl class="nums">
            <div><dd>{num(v.week.came)}</dd><dt>{many(v.week.came, t("Anfrage kam", "request came"), t("Anfragen kamen", "requests came"))}</dt></div>
            <div><dd>{num(v.week.changed)}</dd><dt>{t("habt ihr vorher geändert", "you changed first")}</dt></div>
            {#if v.week.helped + v.week.not}<div><dd>{num(v.week.helped)}<span class="mute">{t(` von ${num(v.week.helped + v.week.not)}`, ` of ${num(v.week.helped + v.week.not)}`)}</span></dd><dt>{t("sagten: hat geholfen", "said: it helped")}</dt></div>{/if}
            {#if v.week.upset}<div><dd><a class="lk2" href="/requests?show=upset">{num(v.week.upset)}</a></dd><dt>{many(v.week.upset, t("war unzufrieden", "was unhappy"), t("waren unzufrieden", "were unhappy"))}</dt></div>{/if}
          </dl>
        </section>{/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .headline {
    max-width: none;
  }
  .head {
    padding-bottom: var(--s4);
  }
  .hi {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .wish {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: var(--s5);
  }
  .hi .wish {
    margin: -14px 0 -2px;
  }
  .wish .b {
    height: 36px;
    padding: 0 14px;
  }
  .sum {
    margin-bottom: 6px;
  }
  .desk {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 320px;
    gap: var(--s5);
    align-items: start;
    margin-bottom: var(--s6);
  }
  .sample {
    display: grid;
    gap: 12px;
  }
  .sample .ct {
    margin: 0;
  }
  .sample blockquote {
    display: grid;
    gap: 4px;
    margin: 0;
    padding-left: 14px;
    border-left: 2px solid var(--hl3);
    color: var(--t2);
    line-height: 1.5;
  }
  .said {
    padding: 14px 16px;
    border-radius: 16px;
    background: var(--field);
    line-height: 1.55;
  }
  .desk.one {
    grid-template-columns: minmax(0, 1fr);
  }
  .deck {
    position: relative;
    isolation: isolate;
    min-width: 0;
  }
  /* A menu opened on the card lies over everything that follows. */
  .deck:has(:global([aria-haspopup="menu"][aria-expanded="true"])) {
    z-index: 5;
  }
  /* What comes next lies underneath. */
  .deck.more::before,
  .deck.most::after {
    content: "";
    position: absolute;
    z-index: -1;
    top: 100%;
    left: 18px;
    right: 18px;
    height: 8px;
    border-radius: 0 0 var(--r-md) var(--r-md);
    background: var(--shade);
    box-shadow: inset 0 -1px 0 var(--hl3);
  }
  .deck.most::after {
    top: calc(100% + 8px);
    left: 38px;
    right: 38px;
    opacity: 0.6;
  }
  .top {
    padding: var(--s5) var(--s6) var(--s6);
  }
  .on-it {
    animation: deal 0.36s var(--ease) both;
  }
  @keyframes deal {
    from {
      opacity: 0;
      transform: translateY(10px);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .on-it {
      animation: none;
    }
  }
  aside .ct {
    margin-bottom: 6px;
    padding: 0 12px;
  }
  .queue {
    max-height: 560px;
    overflow-y: auto;
    scrollbar-width: none;
  }
  .b1 {
    display: block;
    font-weight: 500;
  }
  .two {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    line-height: 1.35;
    text-wrap: pretty;
  }
  .queue :global(+ .card) {
    margin-top: var(--s3);
  }
  .kbd {
    border: 0;
    background: none;
    cursor: pointer;
  }
  .kbd:hover {
    color: var(--ink);
  }
  @media (hover: none) and (pointer: coarse) {
    .kbd {
      display: none;
    }
  }
  .ask {
    color: var(--warn-ink);
    font-weight: 500;
  }
  .new {
    background: var(--ink);
    color: var(--bg-page);
  }
  small {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .queue small {
    margin-top: 1px;
  }
  .ic {
    display: grid;
    place-items: center;
    flex: none;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .hot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warn);
  }
  .row2 {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .row2 .t2 {
    margin-top: 2px;
  }
  .grow {
    flex: 1;
    min-width: 0;
  }
  .bar {
    height: 6px;
    margin-top: 12px;
    border-radius: 3px;
    background: var(--field);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--vizg, var(--grad));
    transition: width 0.6s var(--ease);
  }
  .tick {
    min-width: 64px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .under {
    max-width: 48ch;
    margin: 4px 0 var(--s5);
  }
  .nums {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
    margin-top: var(--s5);
  }
  .nums dd {
    font-size: 1.25rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .nums dd span {
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .nums dt {
    color: var(--t2);
    font-size: var(--t-cap);
    line-height: 1.35;
  }
  .nums > div {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .learn {
    display: grid;
    gap: 14px;
  }
  .learn li {
    display: flex;
    align-items: flex-start;
    gap: 12px;
  }
  .learn li > div {
    flex: 1;
    min-width: 0;
  }
  .learn p {
    line-height: 1.45;
  }
  .foot {
    margin-top: 12px;
  }
  @media (max-width: 1080px) {
    .desk {
      grid-template-columns: minmax(0, 1fr);
    }
    .queue {
      max-height: 320px;
    }
  }
  @media (max-width: 720px) {
    .top {
      padding: var(--s4);
    }
    .tick,
    .wide {
      display: none;
    }
  }
</style>

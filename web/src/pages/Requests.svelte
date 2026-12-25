<script lang="ts">
  // Everyone who asked. Who waits stands on one line of time, so one sees at
  // a glance whether anyone waits too long.
  import { at, data, day, daysTo, go, moves, num, onDay, shortDay, t } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import Begin from "../Begin.svelte";
  import Call from "../Call.svelte";
  import { api, backAt, first, keyOf, live, needs, news, since, unproved, type Decision, type Request } from "../api.ts";
  import { unsent } from "../kept.ts";
  import { stays } from "../stays.svelte.ts";

  let { decisions }: { decisions: Decision[] } = $props();

  type Show = "us" | "due" | "them" | "done" | "alone" | "aside" | "upset"; // the last one is reached from Today only
  const show = $derived((at.query.get("show") as Show) || "us");
  const names: [Exclude<Show, "upset">, string][] = [["us", t("Wartet auf uns", "Waits for us")], ["due", t("Zugesagt", "Promised")], ["them", t("Wartet auf Kunden", "Waits for them")], ["done", t("Erledigt", "Done")], ["aside", t("Beiseite", "Set aside")]];
  const short: Record<Exclude<Show, "upset">, string> = { us: t("Bei uns", "With us"), due: t("Zugesagt", "Promised"), alone: t("Allein", "Alone"), them: t("Bei Kunden", "With them"), done: t("Erledigt", "Done"), aside: t("Beiseite", "Set aside") };
  // Search and filter stand in the address: whoever opens a request and comes back finds both again.
  let text = $state(at.query.get("q") ?? ""), limit = $state(50);
  const q = $derived(text.trim().length > 1 ? text.trim() : "");
  let wrote = untrack(() => q), typed: ReturnType<typeof setTimeout> | undefined;
  const lead = (s: Show, words = "", replace = false) => {
    clearTimeout(typed);
    wrote = words;
    void go("/requests" + (s === "us" && !words ? "" : `?${new URLSearchParams({ ...(s !== "us" && { show: s }), ...(words && { q: words }) })}`), replace);
  };
  $effect(() => {
    const there = at.query.get("q") ?? "";
    if (there !== wrote) text = wrote = there;
  });
  // Whoever has opened a request by then stays there, and finds the words in the address on the way back.
  const settle = () => (clearTimeout(typed), q !== wrote && location.pathname === "/requests" && lead(show, q, true));
  const search = () => (clearTimeout(typed), (typed = setTimeout(settle, 250)));
  $effect(() => () => clearTimeout(typed));
  // What was read says what it was read for: the headline speaks of that, not of the letters just typed.
  const weekAgo = () => new Date(Date.now() - 7 * 864e5).toLocaleDateString("sv"); // as the numbers on Today count
  type Read = { requests: Request[]; total: number; near?: { customer: number; name: string }[]; topic?: { id: number; title: string }; q: string; show: Show };
  const read = async (): Promise<Read> => {
    const of = { q, show };
    const l = q ? api.findRequests({ text: q, limit }) : show === "us" ? api.findRequests({ waits: true, limit: 200 }) : show === "upset" ? api.findRequests({ upset: true, since: weekAgo(), limit }) : show === "due" ? api.findRequests({ due: true, limit: 200 }) : show === "alone" ? api.findRequests({ alone: true, limit }) : api.findRequests({ state: show === "them" ? "waiting" : show, limit });
    return { ...(await l), ...of };
  };
  const list = stays(() => `requests${location.search}`, data(read, live));
  const all = $derived(list.value?.requests ?? []), of = $derived(list.value ?? { q, show, total: 0, near: undefined, topic: undefined });
  const waits = $derived(!of.q && of.show === "us" ? all.filter((r) => r.waitsSince) : []);

  // What needs a word from a person says which one. And who writes because of
  // the same thing waits for one answer, so they stand as one.
  const asks = $derived(new Map(decisions.flatMap((d) => (d.request ? [[d.request.id, d] as const] : []))));
  type Item = { key: string; r: Request; crowd?: Decision; more: Request[] };
  const items = $derived.by(() => {
    const crowds = new Map(waits.length ? decisions.flatMap((d) => ((d.same?.length ?? 0) > 1 ? d.same!.map((r) => [r.id, d] as const) : [])) : []);
    const out: Item[] = [], of = new Map<Decision, Item>();
    for (const r of all) {
      const crowd = asks.has(r.id) ? undefined : crowds.get(r.id), one = crowd && of.get(crowd);
      if (one) one.more.push(r);
      else {
        const item: Item = { key: crowd ? keyOf(crowd) : `r${r.id}`, r, crowd, more: [r] };
        if (crowd) of.set(crowd, item);
        out.push(item);
      }
    }
    return out.map((i) => (i.crowd && i.more.length < 2 ? { ...i, crowd: undefined } : i));
  });
  let open = $state<string[]>([]);

  // The line of time: an hour, a day and a week each get their share.
  const stops = [0, 60, 360, 1440, 4320, 10080], marks = [t("jetzt", "now"), t("1 Std.", "1 h"), t("6 Std.", "6 h"), t("1 Tag", "1 day"), t("3 Tage", "3 days"), t("1 Woche", "1 week")];
  const top = $derived(Math.max(3, stops.findIndex((s) => s * 60000 >= Math.max(0, ...waits.map((r) => Date.now() - +new Date(r.waitsSince!)))) || 3));
  const end = $derived(top < 0 ? stops.length - 1 : top);
  const x = (r: Request) => {
    const m = Math.min(stops[end]!, (Date.now() - +new Date(r.waitsSince!)) / 60000), i = Math.max(1, stops.findIndex((s) => s >= m));
    return ((i - 1 + (m - stops[i - 1]!) / (stops[i]! - stops[i - 1]!)) / end) * 100;
  };
  let wide = $state(800);
  // Two rows of faces; who finds no room there is counted at the place they would have.
  type Dot = { i: Item; r: Request; x: number; row: number; also: Item[] };
  const dots = $derived.by(() => {
    const near = (40 / Math.max(200, wide)) * 100, rows: Dot[] = [], out: Dot[] = [];
    for (const d of (waits.length ? items : []).map((i) => ({ i, r: i.r, x: x(i.r) })).sort((a, b) => a.x - b.x)) {
      const row = [0, 1].find((n) => !rows[n] || d.x - rows[n]!.x >= near);
      if (row === undefined) rows[1]!.also.push(d.i);
      else out.push((rows[row] = { ...d, row, also: [] }));
    }
    return out;
  });
  const height = $derived((Math.max(0, ...dots.map((d) => d.row)) + 1) * 40);
  const people = (l: Item[]) => l.reduce((n, i) => n + i.more.length, 0);
  /** Down to their row in the list. */
  const show1 = (r: Request) => {
    const to = document.querySelector<HTMLElement>(`[data-row][href="/requests/${r.id}"]`);
    to?.focus({ preventScroll: true });
    to?.scrollIntoView({ block: "center", behavior: moves() ? "smooth" : "auto" });
  };

  const headline = $derived.by(() => {
    if (!list.value) return t("Anfragen", "Requests");
    const { q, show } = of;
    if (q) return of.total === 1 ? t("Eine Anfrage passt.", "One request fits.") : t(`${num(of.total)} Anfragen passen.`, `${num(of.total)} requests fit.`);
    if (show === "us") return !all.length ? t("Niemand wartet auf uns.", "Nobody waits for us.") : all.length === 1 ? t("Ein Mensch wartet auf uns.", "One person waits for us.") : t(`${num(all.length)} Menschen warten auf uns.`, `${num(all.length)} people wait for us.`);
    if (show === "due") return !all.length ? t("Nichts Zugesagtes ist offen.", "Nothing promised is open.") : t("Das haben wir zugesagt.", "This is what we promised.");
    if (show === "alone") return t("Das habe ich allein beantwortet.", "I answered these by myself.");
    if (show === "upset") return !all.length ? t("Diese Woche war niemand unzufrieden.", "Nobody was unhappy this week.") : all.length === 1 ? t("Ein Mensch war diese Woche unzufrieden.", "One person was unhappy this week.") : t(`${num(all.length)} Menschen waren diese Woche unzufrieden.`, `${num(all.length)} people were unhappy this week.`);
    return show === "them" ? t("Hier sind die Kunden am Zug.", "Here it is the customers' turn.") : show === "done" ? t("Das ist erledigt.", "This is done.") : t("Das waren keine Anfragen.", "These were no requests.");
  });
  // Color is for what is up to us: a day agreed on for later, or a customer whose turn it is, is no alarm.
  const ours = (r: Request) => r.state === "you" || r.state === "working";
  const alarm = (r: Request) => ours(r) && !r.later && r.urgent > 0;
  const open1 = (r: Request) => (asks.has(r.id) ? unproved(asks.get(r.id)!) : []);
  const found = (r: Request) => (of.q ? r.found : of.show === "alone" ? r.answer : undefined);
  // What we promised, by day: what is late first, then what has none.
  const byDay = $derived.by(() => {
    const out: { title: string; late?: boolean; l: Request[] }[] = [];
    for (const r of of.show === "due" && !of.q ? all : []) {
      const on = r.state === "done" || r.state === "aside" ? "" : r.dueAt, late = !!on && daysTo(on) < 0, title = late ? t("Überfällig", "Overdue") : on ? day(on).replace(/^./, (c) => c.toUpperCase()) : t("Ohne Tag", "No day");
      if (out.at(-1)?.title !== title) out.push({ title, late, l: [] });
      out.at(-1)!.l.push(r);
    }
    return out;
  });
  // Who has it and by when, where the state does not say so already.
  const more = (r: Request) => [r.ownerName && !who(r).includes(r.ownerName) && t(`bei ${first(r.ownerName)}`, `with ${first(r.ownerName)}`), r.dueAt && ours(r) && (daysTo(r.dueAt) < 0 ? t(`überfällig seit ${day(r.dueAt)}`, `overdue since ${day(r.dueAt)}`) : t(`bis ${day(r.dueAt)}`, `by ${day(r.dueAt)}`))].filter(Boolean).join(", ");
  const who = (r: Request) => (of.show === "alone" && !of.q && ["waiting", "done"].includes(r.state) && !r.happy ? "" : r.later && ours(r) ? backAt(r.later) : r.call && ours(r) ? t("Bitte anrufen", "Please call") : r.state === "working" ? (r.said ? t(`${first(r.said)} hat etwas dazu gesagt`, `${first(r.said)} said something about it`) : t("Ich schreibe gerade", "I am writing")) : r.state === "you" ? (r.ownerName ? t(`Liegt bei ${r.ownerName}`, `${r.ownerName} has it`) : asks.has(r.id) ? needs(asks.get(r.id)!) : t("Braucht dich", "Needs you")) : r.state === "waiting" ? (r.asks ? t(`Wartet auf ${r.asks}`, `Waiting for ${r.asks}`) : r.dueAt ? t(`Kommt ${shortDay(r.dueAt)} wieder`, `Comes back ${shortDay(r.dueAt)}`) : r.channel === "us" ? t("Verschickt", "Sent") : t("Beantwortet", "Answered")) : r.state === "done" ? (r.happy > 0 ? t("Hat geholfen", "Helped") : t("Erledigt", "Done")) : r.why || t("Beiseite", "Set aside"));

  let calling = $state(false), beginning = $state(false);
</script>

<div class="page">
  <header class="head side">
    <h1 class="headline long">{headline}</h1>
    <div class="both"><button class="b l" onclick={() => (calling = true)}><Icon name="phone" size={14} />{t("Anruf notieren", "Note a call")}{#if unsent.all("call").length}<span class="tag">{t("Entwurf", "Draft")}</span>{/if}</button><button class="b l" onclick={() => (beginning = true)}><Icon name="write" size={14} />{t("Nachricht schreiben", "Write a message")}{#if unsent.get("begin")}<span class="tag">{t("Entwurf", "Draft")}</span>{/if}</button></div>
  </header>
  <div class="bar">
    <div class="seg" role="radiogroup" aria-label={t("Was gezeigt wird", "What is shown")}>{#each names as [k, l] (k)}<button role="radio" aria-checked={(show === k || (show === "alone" && k === "done")) && !q} onclick={() => ((text = ""), (limit = 50), lead(k))}><span class="far">{l}</span><span class="near">{short[k]}</span></button>{/each}</div>
    {#if show === "done" || show === "alone"}<button class="b sm only" aria-pressed={show === "alone" && !q} onclick={() => ((text = ""), (limit = 50), lead(show === "alone" ? "done" : "alone"))}><Icon name="ai" size={14} />{t("Allein beantwortet", "Answered alone")}</button>{/if}
    <label class="search"><Icon name="search" size={16} /><input class="in" type="search" bind:value={text} oninput={search} placeholder={t("Name, Adresse oder Worte", "Name, address or words")} aria-label={t("Anfragen suchen", "Search requests")} /></label>
  </div>

  {#if waits.length > 1}
    <section class="card line" aria-label={t("Wie lange sie warten", "How long they wait")}>
      <div class="dots" bind:clientWidth={wide} style:height="{height}px">
        {#each dots as d (d.i.key)}
          {#if d.also.length}{@const l = [d.i, ...d.also]}<button type="button" class="crowd plus" class:hot={l.some((i) => i.crowd || alarm(i.r))} style:left="{d.x}%" style:bottom="{d.row * 40}px" title={l.slice(0, 12).map((i) => i.r.name).join(", ")} aria-label={t(`${people(l)} weitere, zu ihnen in der Liste`, `${people(l)} more, to them in the list`)} onclick={() => show1(l.at(-1)!.r)}>+{people(l)}</button>
          {:else if d.i.crowd}<a href="/?card={d.i.key}" class="hot crowd" style:left="{d.x}%" style:bottom="{d.row * 40}px" title="{news(d.i.crowd)}, {since(d.r.waitsSince!)}">{d.i.more.length}</a>
          {:else}<a href="/requests/{d.r.id}" class:hot={alarm(d.r)} style:left="{d.x}%" style:bottom="{d.row * 40}px" title="{d.r.name}, {since(d.r.waitsSince!)}: {d.r.gist}"><Avatar name={d.r.name} size={34} /></a>{/if}
        {/each}
      </div>
      <ol class="axis" aria-hidden="true">{#each marks.slice(0, end + 1) as m, i (i)}<li style:left="{(i / end) * 100}%">{m}</li>{/each}</ol>
    </section>
  {/if}

  {#if list.fault && !list.value}<section class="card"><Fault fault={list.fault} again={list.again} /></section>
  {:else if !list.value}<div class="wait" style:height="320px"></div>
  {:else if !all.length}
    <section class="card">
      {#if of.q && of.near?.length}<Empty mood="think" title={t(`„${of.q}“ finde ich nicht.`, `I do not find “${of.q}”.`)} text={t("Meinst du vielleicht:", "Do you mean, perhaps:")}>{#each of.near as x (x.customer)}<button class="b l" onclick={() => ((text = x.name), lead(show, x.name))}>{x.name}</button>{/each}</Empty>
      {:else if of.q && of.topic}{@const topic = of.topic}<Empty mood="think" title={t("Das hat noch niemand gefragt.", "Nobody has asked this yet.")} text={t(`Im Thema „${topic.title}“ steht etwas dazu.`, `The topic “${topic.title}” says something about it.`)}><a class="b l" href="/topics/{topic.id}">{t("Zum Thema", "To the topic")}</a></Empty>
      {:else if of.q}<Empty mood="think" title={t("Dazu finde ich nichts.", "I find nothing for this.")} text={t("Versuch es mit einem Namen, einer Adresse oder einem anderen Wort.", "Try a name, an address or another word.")} />
      {:else if of.show === "due"}<Empty mood="happy" title={t("Alles gehalten.", "All kept.")} text={t("Was ihr zusagt, etwa einen Rückruf oder eine Lieferung, steht hier nach Tagen.", "What you promise, such as a call back or a delivery, stands here by day.")} />
      {:else if of.show === "us"}<Empty mood="happy" title={t("Alle haben eine Antwort.", "Everyone has an answer.")} text={t("Neue Anfragen erscheinen hier von selbst.", "New requests appear here by themselves.")} />
      {:else}<Empty title={t("Hier ist noch nichts.", "Nothing here yet.")} />{/if}
    </section>
  {:else}
    <section class="card list">
      <ul class="rows" data-walk="rows" onclickcapture={settle}>
        {#snippet row(r: Request)}
          <a class="row" href="/requests/{r.id}" data-row>
            <Avatar name={r.name} size={36} />
            <span class="mid"><span class="cut b1">{r.gist || r.subject || t("Neue Anfrage", "New request")}</span><small class="cut">{[r.name, r.topicTitle, more(r)].filter(Boolean).join(", ")}</small>{#if found(r)}<small class="hit" class:two={of.show === "alone"}>{found(r)}</small>{/if}{#if alarm(r)}<small class="narrow warn">{r.urgentWhy || t("Eilt", "Urgent")}</small>{/if}<small class="near needs" class:warn={open1(r).length}>{#if unsent.about(r.id)}{t("Entwurf von dir, ", "Your draft, ")}{/if}{who(r)}</small></span>
            {#if alarm(r)}<span class="tag hot2 cut">{r.urgentWhy || t("Eilt", "Urgent")}</span>{/if}
            {#if unsent.about(r.id)}<span class="tag far">{t("Entwurf", "Draft")}</span>{/if}
            <span class="who small t2 cut" class:warn={open1(r).length} title={who(r)}>{who(r)}</span>
            <span class="when small mute">{since(r.waitsSince || r.lastAt)}</span>
          </a>
        {/snippet}
        {#each byDay as g (g.title)}
          <li class="day" class:warn={g.late}><h2 class="small">{g.title}</h2></li>
          {#each g.l as r (r.id)}
            <li class="kept">
              <a class="row" href="/requests/{r.id}" data-row>
                <Avatar name={r.name} size={36} />
                <span class="mid"><span class="cut b1">{(!r.call && r.state !== "done" && r.dueAt && r.dueWhy) || (!r.call && r.todo) || r.gist}</span><small class="cut">{[r.name, r.call ? r.dueWhy : r.dueAt && r.dueWhy && r.todo, !r.call && r.gist].filter(Boolean).join(", ")}</small></span>
                <span class="small t2 cut whose">{r.ownerName ? first(r.ownerName) : t("Alle", "Everyone")}</span>
              </a>
              {#if r.call && r.phone}<a class="b sm" href="tel:{r.phone.replace(/[^\d+]/g, "")}" aria-label={t(`${r.name} anrufen, ${r.phone}`, `Call ${r.name}, ${r.phone}`)}><Icon name="phone" size={14} /><span class="far">{r.phone}</span></a>{/if}
            </li>
          {/each}
        {/each}
        {#each byDay.length ? [] : items as i (i.key)}
          <li>
            {#if i.crowd}
              {@const on = open.includes(i.key)}
              <div class="row many">
                <span class="crowd">{i.more.length}</span>
                <a class="mid" href="/?card={i.key}" data-row><span class="cut b1">{news(i.crowd)}</span><small class="cut">{t(`${i.more[0]!.name}, ${i.more[1]!.name}${i.more.length > 2 ? ` und ${num(i.more.length - 2)} mehr` : ""}. Eine Antwort für alle.`, `${i.more[0]!.name}, ${i.more[1]!.name}${i.more.length > 2 ? ` and ${num(i.more.length - 2)} more` : ""}. One answer for all.`)}</small></a>
                <button class="b sm" aria-expanded={on} onclick={() => (open = on ? open.filter((k) => k !== i.key) : [...open, i.key])} aria-label={on ? t("Zuklappen", "Close") : t("Einzeln zeigen", "Show one by one")}><span class="far">{on ? t("Zuklappen", "Close") : t("Einzeln", "One by one")}</span><span class="fold" class:on><Icon name="caret" size={14} /></span></button>
                <span class="when small mute">{since(i.r.waitsSince || i.r.lastAt)}</span>
              </div>
              {#if on}<ul class="in-it">{#each i.more as r (r.id)}<li>{@render row(r)}</li>{/each}</ul>{/if}
            {:else}{@render row(i.r)}{/if}
          </li>
        {/each}
      </ul>
      {#if all.length < of.total && of.show !== "us" && of.show !== "due"}<button class="b l more" onclick={() => ((limit += 50), void list.again())}>{t("Ältere zeigen", "Show older")}</button>{/if}
    </section>
  {/if}
</div>

{#if beginning}<Begin onclose={() => (beginning = false)} />{/if}
{#if calling}<Call onclose={() => (calling = false)} />{/if}

<style>
  .day {
    padding: 14px 12px 4px;
    color: var(--t2);
  }
  .day h2 {
    font-weight: 600;
  }
  .kept {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-right: 12px;
  }
  .kept .row {
    flex: 1;
    min-width: 0;
  }
  .whose {
    max-width: 90px;
  }
  .side {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 16px 24px;
  }
  .side .headline {
    flex: 1 1 24rem;
  }
  .both {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-bottom: 4px;
  }
  .search {
    position: relative;
    flex: 1 1 220px;
    max-width: 380px;
    margin-left: auto;
  }
  .search :global(svg) {
    position: absolute;
    top: 50%;
    left: 14px;
    color: var(--mute);
    transform: translateY(-50%);
  }
  .search .in {
    padding-left: 40px;
    border-radius: var(--r-pill);
  }
  .line {
    padding: var(--s5) var(--s6) 44px;
  }
  .dots {
    position: relative;
  }
  .dots > * {
    position: absolute;
    transform: translateX(-50%);
    border-radius: 50%;
    transition: transform var(--d2) var(--ease);
  }
  .dots > *:is(:hover, :focus-visible) {
    z-index: 2;
    transform: translateX(-50%) scale(1.15);
  }
  .dots .hot {
    box-shadow: 0 0 0 2px var(--bg-page), 0 0 0 4px var(--warn);
  }
  .axis {
    position: relative;
    height: 1px;
    margin-top: 10px;
    background: linear-gradient(90deg, var(--ok), var(--hl3) 30%, var(--warn));
  }
  .axis li {
    position: absolute;
    top: 9px;
    transform: translateX(-50%);
    color: var(--mute);
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  .axis li:first-child {
    transform: none;
  }
  .axis li:last-child {
    transform: translateX(-100%);
  }
  .crowd {
    display: grid;
    flex: none;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .dots .crowd {
    width: 34px;
    height: 34px;
    text-decoration: none;
  }
  .dots .plus {
    border: 0;
    background: var(--field);
    color: var(--ink);
  }
  .many .mid {
    color: inherit;
    text-decoration: none;
  }
  .fold {
    display: grid;
    transition: transform var(--d2) var(--ease);
  }
  .fold.on {
    transform: rotate(180deg);
  }
  .in-it {
    margin-left: 48px;
    border-left: 1px solid var(--hl);
  }
  .near,
  .narrow {
    display: none;
  }
  .warn {
    color: var(--warn-ink);
  }
  .only[aria-pressed="true"] {
    background: var(--ink) !important;
    color: var(--bg-page);
  }
  .hit.two {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }
  .hit {
    margin-top: 2px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .list {
    container-type: inline-size;
  }
  .list .row {
    scroll-margin: 90px 0 130px;
  }
  /* What it is about goes before why it is urgent: with less room the reason moves below it. */
  @container (max-width: 860px) {
    .hot2 {
      display: none;
    }
    .narrow {
      display: block;
    }
    .who {
      flex-basis: 168px !important;
    }
    .b1.cut {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      line-height: 1.35;
      white-space: normal;
    }
  }
  .b1 {
    display: block;
    font-weight: 500;
  }
  small {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .hot2 {
    height: auto;
    min-height: 24px;
    max-width: 13.75rem;
    border-radius: 12px;
    text-wrap: balance;
    background: color-mix(in oklch, var(--warn) 16%, transparent);
    color: var(--warn-ink);
  }
  .who {
    flex: 0 1 200px;
    text-align: right;
  }
  .when {
    flex: 0 0 72px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .more {
    margin-top: 12px;
  }
  @media (max-width: 720px) {
    .search {
      flex-basis: 100%;
      max-width: none;
      order: 3;
    }
    .who,
    .hot2,
    .far {
      display: none;
    }
    .near {
      display: block;
    }
    .needs {
      margin-top: 2px;
      color: var(--ink);
      font-weight: 500;
    }
    .needs.warn {
      color: var(--warn-ink);
    }
    .many .b {
      order: 1;
      width: 32px;
      height: 32px;
      padding: 0;
      justify-content: center;
    }
    .seg {
      flex: 1 1 100%;
    }
    .seg > button {
      flex: 1;
      padding: 0 6px;
    }
    .when {
      flex-basis: auto;
      align-self: flex-start;
      padding-top: 2px;
    }
    .in-it {
      margin-left: 18px;
    }
    /* On a phone it would push the list off the first screen. */
    .line {
      display: none;
    }
  }
</style>

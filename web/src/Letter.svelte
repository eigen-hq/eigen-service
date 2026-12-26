<script lang="ts">
  // An answer as the customer will read it. Every price, day and number in it
  // is marked with where it stands; pressing one shows the place. Pressing
  // the text lets one write in it, and the marks follow while one types.
  import { moves, pathOf, t } from "@cell/app";
  import End from "./End.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { tick, untrack, type Snippet } from "svelte";
  import { api, type Checked, type Fact } from "./api.ts";
  import Price from "./Price.svelte";

  let { request, text, topics = [], more, check, change, still = false, place = "", ending = true, greeting = "", begun = false, unsure = $bindable(false), vouched = $bindable([]), vows = $bindable([]), read = $bindable(), under = 0, seen, head, children, beside, tools }: { request: number; text: string; topics?: number[]; /** What else goes with it: another address, files. */ more?: { to?: string; files?: number[]; private?: boolean; written?: string; draft?: string; vows?: string[]; doubts?: string[] }; check?: Checked; change?: (text: string) => void; still?: boolean; place?: string; ending?: boolean; /** What is put before it for each of many. */ greeting?: string; /** One is in the middle of writing it. */ begun?: boolean; /** Something in it stands nowhere. */ unsure?: boolean; /** What that is: whoever sends it says that it is right. */ vouched?: string[]; /** What it promises: whoever sends it says that they keep it. */ vows?: string[]; /** Its end was on the screen; unknown until one has looked. */ read?: boolean; /** How much of the window's lower edge is covered. */ under?: number; /** Looked up anew. */ seen?: (c: Checked) => void; /** Whom it goes to, above the text. */ head?: Snippet; /** What goes along, below it. */ children?: Snippet; /** The same in the language of the people here. */ beside?: Snippet; /** Beside "Change it". */ tools?: Snippet } = $props();
  const given = untrack(() => text); // what the check that came along is about
  let now = $state.raw<Checked>();
  let checked = $state(""); // the text the marks belong to
  let writing = $state(untrack(() => !still && (!text || begun)));
  let picked = $state.raw<Fact>();
  let area = $state<HTMLTextAreaElement>(), end = $state<ReturnType<typeof End>>(), source = $state<HTMLElement>();

  const known = $derived(now ?? check);
  const facts = $derived((known?.facts ?? []).filter((f) => text.slice(f.start, f.end) === f.text));

  // A price from a topic that no longer holds is changed right here: pressed, or written over in the text.
  let opened = $state.raw<Fact>();
  const isPrice = (f: Fact) => !still && !!change && f.kind === "money" && f.state === "proved" && /^topic\/\d+$/.test(f.ref ?? "") && f.text.match(/\d[\d.,]*/g)?.length === 1;
  // The page may look everything up again while one types.
  const held = $derived(opened && facts.find((f) => f.ref === opened!.ref && f.text === opened!.text));
  const over = $derived.by(() => {
    const one = (l: Fact[]) => (new Set(l.map((f) => f.text)).size === 1 ? l[0] : undefined), here = new Set(facts.map((f) => f.text));
    const fact = one((check?.facts ?? []).filter((f) => isPrice(f) && !here.has(f.text))), fresh = one(open.filter((f) => f.kind === "money" && !f.off));
    return fact && fresh ? { fact, now: fresh.text } : held && !writing ? { fact: held, now: "" } : undefined;
  });
  async function kept(is: string, stays: boolean) {
    const was = opened;
    picked = opened = undefined;
    // In what one typed oneself it is put in here. An answer of the agent has it already.
    if (was && (begun || stays)) return change?.(facts.filter((f) => f.text === was.text && f.ref === was.ref).reduceRight((s, f) => s.slice(0, f.start) + is + s.slice(f.end), text));
    const s = text, c = await api.checkAnswer({ request, text: s, topics, ...more }).catch(() => undefined);
    if (c && s === text) (now = c), (checked = s), seen?.(c);
  }

  const open = $derived(facts.filter((f) => f.state === "open"));
  const off = $derived(open.find((f) => f.off));
  const doubts = $derived((known?.doubts ?? []).filter((d) => text.includes(d)));
  const promised = $derived((known?.vows ?? []).filter((v) => text.includes(v)));
  $effect(() => {
    unsure = open.length + doubts.length + promised.length > 0;
    vouched = [...open.map((f) => f.text), ...doubts];
    vows = promised;
  });
  /** The keyboard goes into the text, to its end. */
  export function focus() {
    writing = true;
    void tick().then(() => {
      area?.focus({ preventScroll: true });
      area?.setSelectionRange(text.length, text.length);
      area?.closest(".l")?.scrollIntoView({ block: "nearest", behavior: moves() ? "smooth" : "auto" });
    });
  }
  export const on = () => end?.on();
  // On a phone the line that says where it stands lies below the edge.
  const press = (f: Fact) => ((picked = f), (opened = isPrice(f) ? f : undefined), void tick().then(() => source?.scrollIntoView({ block: "nearest", behavior: moves() ? "smooth" : "auto" })));

  $effect(() => {
    const s = text;
    if (still || (!writing && check && checked === "" && s === given && !untrack(() => now))) return;
    if (s === untrack(() => checked)) return;
    let on = true;
    const w = setTimeout(async () => {
      try {
        const c = await api.checkAnswer({ request, text: s, topics, ...more });
        if (on) (now = c), (checked = s), (picked = undefined), seen?.(c);
      } catch {
        // The marks wait; sending checks again.
      }
    }, 350);
    return () => ((on = false), clearTimeout(w));
  });

  type Part = { s: string; f?: Fact; /** Someone here has to keep it, or it stands nowhere: marked, too. */ mark?: boolean };
  /** A stretch without facts, with what it promises and what the second look doubts marked in it. */
  const plain = (from: number, to: number): Part[] => {
    const at = [...promised, ...doubts].map((v) => [text.indexOf(v), text.indexOf(v) + v.length] as const).filter(([a, b]) => a < to && b > from).sort((a, b) => a[0] - b[0]);
    const out: Part[] = [];
    let on = from;
    for (const [a, b] of at) {
      if (b <= on) continue;
      if (a > on) out.push({ s: text.slice(on, a) });
      out.push({ s: text.slice(Math.max(on, a), Math.min(b, to)), mark: true });
      on = Math.min(b, to);
    }
    if (on < to || !out.length) out.push({ s: text.slice(on, to) });
    return out;
  };
  const parts = $derived.by(() => {
    const out: Part[] = [];
    let at = 0;
    for (const f of facts) {
      if (f.start < at) continue;
      if (f.start > at) out.push(...plain(at, f.start));
      out.push({ s: f.text, f });
      at = f.end;
    }
    out.push(...plain(at, text.length));
    return out;
  });

  // A full stop stays with the number before it, also at the end of a line.
  const tight = $derived(parts.map((p, i) => (p.f ? (/^[.,;:!?)”“"]+/.exec(parts[i + 1]?.s ?? "")?.[0] ?? "") : "")));

  async function write(e: MouseEvent) {
    if (still) return;
    // The caret lands where one pressed.
    let to = text.length;
    const p = document.caretPositionFromPoint?.(e.clientX, e.clientY);
    const span = p?.offsetNode.parentElement?.closest<HTMLElement>("[data-from]");
    if (p && span) to = Number(span.dataset.from) + p.offset;
    writing = true;
    await tick();
    area?.focus();
    area?.setSelectionRange(to, to);
  }
  // What was looked up, in words: a letter can promise much beside its two prices, and of that this line says nothing.
  const und = (l: string[]) => (l.length < 2 ? (l[0] ?? "") : `${l.slice(0, -1).join(", ")}${t(" und ", " and ")}${l.at(-1)}`);
  const some = (l: string[]) => und(l.length > 4 ? [...l.slice(0, 3), t(`${l.length - 3} weitere Angaben`, `${l.length - 3} more facts`)] : l);
  const once = (l: string[]) => [...new Set(l)];
  const looked = $derived.by(() => {
    const at = (f: Fact) => (f.ref?.startsWith("message/") ? t("im Gespräch", "in the conversation") : t(`in „${f.name}“`, `in “${f.name}”`));
    const ours = facts.filter((f) => f.state === "proved" && f.ref !== "calendar"), theirs = once(facts.filter((f) => f.state === "said").map((f) => f.text)), says = once(ours.map((f) => f.text)), days = once(facts.map((f) => f.text));
    const stands = (l: string[]) => (l.length > 1 ? t("stehen", "stand") : t("steht", "stands"));
    if (!says.length) return theirs.length ? t(`${some(theirs)} ${stands(theirs)} in der Anfrage.`, `${some(theirs)} ${stands(theirs)} in the request.`) : t(`${some(days)} ${days.length > 1 ? "passen" : "passt"} zum Kalender.`, `${some(days)} ${days.length > 1 ? "fit" : "fits"} the calendar.`);
    return `${some(says)} ${stands(says)} ${und(once(ours.map(at)))}${theirs.length ? t(`, ${some(theirs)} in der Anfrage`, `, ${some(theirs)} in the request`) : ""}.`;
  });
  let from = 0;
  const starts = $derived(((from = 0), parts.map((p) => ((from += p.s.length), from - p.s.length))));
  const says = (f: Fact) =>
    f.off && f.quote ? f.quote : f.off === "stale" ? t("war an dem Tag richtig, an dem ich es schrieb. Und jetzt?", "was right on the day I wrote it. And now?") : f.off === "wrong" ? t("passt nicht zu dem Tag daneben.", "does not fit the day beside it.") : f.ref === "calendar" ? t("passt zum Kalender.", "fits the calendar.") : f.state === "open" ? t("steht nirgends. Stimmt das?", "stands nowhere. Is it right?") : f.state === "said" ? t("hat der Kunde geschrieben", "the customer wrote it") : f.ref?.startsWith("message/") ? t("steht im Gespräch", "stands in the conversation") : t(`steht in „${f.name}“`, `stands in “${f.name}”`);
</script>

<div class="l" class:still>
  {@render head?.()}
  <div class="both" class:two={beside}><div>
  {#if greeting}<div class="end hello">{greeting}</div>{/if}
  {#if writing}
    <div class="w">
      <div class="paper mirror" aria-hidden="true">{#each parts as p, i (i)}{#if p.f}<mark class={p.f.state}>{p.s}</mark>{:else if p.mark}<mark class="open">{p.s}</mark>{:else}{p.s}{/if}{/each}{"\u200b"}</div>
      <textarea class="paper" bind:this={area} value={text} rows="3" aria-label={t("Antwort an den Kunden", "Answer to the customer")} placeholder={place || t("Schreib die Antwort …", "Write the answer …")} oninput={(e) => change?.(e.currentTarget.value)}></textarea>
    </div>
  {:else}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="paper read" onclick={write}>
      {#each parts as p, i (i)}{#if p.f}<span class="hold"><button type="button" class="f {p.f.state}" aria-pressed={picked === p.f} onmouseenter={() => (picked = p.f)} onfocus={() => (picked = p.f)} onclick={(e) => (e.stopPropagation(), press(p.f!))}>{p.s}</button>{#if tight[i]}<span data-from={starts[i + 1]}>{tight[i]}</span>{/if}</span>{:else}{@const cut = tight[i - 1]?.length ?? 0}<span class:vow={p.mark} data-from={starts[i]! + cut}>{p.s.slice(cut)}</span>{/if}{/each}
    </div>
  {/if}
  {#if !still}<End bind:this={end} bind:read {under} pad={16} />{/if}
  {#if ending && known?.ending}<div class="end">{known.ending.trim().replace(/\n+/g, still ? "\n" : ", ")}</div>{/if}
  </div>{@render beside?.()}</div>
  {@render children?.()}
  {#if !still}
    <div class="src" aria-live="polite" bind:this={source}>
      {#if picked && !writing}
        <span class="dot {picked.state}"></span>
        <span class="mid"><b>{picked.text}{picked.off && picked.quote ? ":" : ""}</b> {says(picked)}{#if picked.quote && picked.state !== "open" && picked.ref !== "calendar"}<q>{picked.quote}</q>{/if}</span>
        {#if picked.ref && pathOf(picked.ref)}<a class="lk" href={pathOf(picked.ref)}>{t("Öffnen", "Open")}</a>{/if}
      {:else if off}
        <span class="dot open"></span>
        <span class="mid"><b>{off.text}{off.quote ? ":" : ""}</b> {says(off)}</span>
      {:else if open.length || doubts.length || promised.length}
        <span class="dot open"></span>
        <span class="mid">{#if open.length}<b>{open.map((f) => f.text).join(", ")}</b> {open.length === 1 ? t("steht nirgends, wo ich nachsehen kann. Stimmt das?", "stands nowhere I can look it up. Is it right?") : t("stehen nirgends, wo ich nachsehen kann. Stimmt das?", "stand nowhere I can look them up. Are they right?")} <span class="t2">{t("Nachgesehen habe ich nur Zahlen, Tage und Preise.", "I only looked up numbers, days and prices.")}</span>{/if}{#if doubts.length}<span class="kept">{t("Das hat niemand gesagt:", "Nobody said this:")} <b>{doubts[0]!.replace(/[.!?]+$/, "")}</b>. {t("Stimmt es?", "Is it right?")}</span>{/if}{#if promised.length}<span class="kept">{t("Zugesagt wird:", "It promises:")} <b>{some(promised.map((v) => v.replace(/^(Wir|Ich|Du|Ihr|Das|Die|Der|Den|We|You|The)\b/, (w) => w.toLowerCase())))}</b>. {t("Haltet ihr das?", "Will you keep that?")}</span>{/if}</span>
      {:else if facts.length}
        <span class="dot proved"></span>
        <span class="mid">{looked}</span>
      {:else if known && text.trim()}
        <span class="dot"></span><span class="mid">{t("Keine Zahlen, Tage oder Preise darin.", "No numbers, days or prices in it.")}</span>
      {/if}
      {@render tools?.()}
      {#if !writing}<button type="button" class="b sm" onclick={write}><Icon name="write" size={14} />{t("Selbst ändern", "Change it")}</button>{/if}
    </div>
    {#if over}{#key over.fact.ref + over.fact.text + over.now}<Price fact={over.fact} topic={Number(over.fact.ref!.slice(6))} now={over.now} done={kept} />{/key}{/if}
  {/if}
</div>

<style>
  .both {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  @container (min-width: 620px) {
    .two {
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    }
  }
  .l {
    scroll-margin: 80px 0 200px;
    container-type: inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    border-radius: var(--r-md);
    background: var(--field);
  }
  .paper {
    padding: 16px 18px;
    font-size: var(--t-lead);
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    letter-spacing: 0;
  }
  .read {
    cursor: text;
    user-select: text;
  }
  .still .read {
    cursor: auto;
  }
  .w {
    display: grid;
  }
  .w > * {
    grid-area: 1 / 1;
  }
  .mirror {
    color: transparent;
    pointer-events: none;
  }
  textarea {
    display: block;
    width: 100%;
    min-height: 120px;
    margin: 0;
    border: 0;
    border-radius: inherit;
    background: none;
    resize: none;
    overflow: hidden;
    outline: none;
  }
  /* One ring, around the letter: the text field has none of its own. */
  textarea:focus-visible {
    outline: none;
  }
  .l:has(textarea:focus-visible) {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .end.hello {
    padding-top: 14px;
    padding-bottom: 0;
    font-size: var(--t-lead);
  }
  mark {
    color: transparent;
    background: none;
  }
  .f {
    display: inline;
    padding: 0;
    white-space: normal;
    border: 0;
    border-radius: 3px;
    background: none;
    font: inherit;
    text-align: inherit;
    transition: background var(--d1) var(--ease);
  }
  .hold {
    white-space: nowrap;
  }
  .f:is(:hover, [aria-pressed="true"]) {
    background: var(--tint2);
  }
  :is(.f, mark).proved {
    text-decoration: underline 1.5px color-mix(in oklch, var(--ok) 70%, transparent);
    text-underline-offset: 4px;
  }
  :is(.f, mark).said {
    text-decoration: underline 1.5px dotted var(--mute);
    text-underline-offset: 4px;
  }
  :is(.f, mark).open,
  .vow {
    background: color-mix(in oklch, var(--warn) 22%, transparent);
    box-shadow: 0 0 0 2px color-mix(in oklch, var(--warn) 22%, transparent);
    border-radius: 2px;
  }
  .end {
    padding: 0 18px 14px;
    color: var(--mute);
    line-height: 1.5;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .src {
    scroll-margin-bottom: 190px;
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 48px;
    padding: 8px 10px 8px 18px;
    border-top: 1px solid var(--hl);
    color: var(--t2);
    font-size: var(--t-sm);
  }
  /* What it says changes while one types; two lines have their place, so the yes below keeps its own. */
  .w ~ .src,
  .l:has(.w) .src {
    min-height: 60px;
  }
  .src .mid {
    flex: 1;
    min-width: 0;
    line-height: 1.4;
  }
  .src b {
    color: var(--ink);
  }
  q {
    margin-left: 6px;
    color: var(--mute);
    quotes: none;
  }
  .kept:not(:first-child) {
    display: block;
  }
  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--mute);
  }
  .dot.proved {
    background: var(--ok);
  }
  .dot.open {
    background: var(--warn);
  }
  @media (max-width: 720px) {
    .paper {
      padding: 14px;
    }
    .end {
      padding: 0 14px 12px;
    }
    .src {
      flex-wrap: wrap;
      padding-left: 14px;
    }
    .src .mid {
      flex-basis: calc(100% - 40px);
    }
  }
</style>

<script lang="ts">
  // What needs a person, one thing at a time, and what was done without them.
  import { ago, at, call, data, Doing, first, more, moves, num, t, tell, undo, when, type Data, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Proposal from "@cell/app/Proposal.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick, untrack } from "svelte";
  import { api, keyOf as key, many, needs, over, signs, since, span, spanOf, type Decision, type Today } from "../api.ts";
  import Bars from "../Bars.svelte";
  import Card from "../Decision.svelte";
  import Drafts from "../Drafts.svelte";
  import First from "../First.svelte";
  import Judge from "../Judge.svelte";
  import Next from "../Next.svelte";
  import Quote from "../Quote.svelte";

  let { me, today }: { me: Me; today: Data<Today> } = $props();
  const people = data(() => call<{ people: { sub: string; name: string }[] }>("listPeople"), ["kit_person"]);
  const v = $derived(today.value);
  let gone = $state<string[]>([]), picked = $state(at.query.get("card") ?? ""), deck = $state<HTMLElement>();
  const all = $derived((v?.decisions ?? []).filter((d) => !gone.includes(key(d))));
  const now = $derived(all.find((d) => key(d) === picked) ?? all[0]);
  const nowKey = $derived(now && key(now));
  const left = $derived(all.length + (v?.more ?? 0));
  // Led here to one of them (/?card=c12), the list shows where it stands.
  function reach(list: HTMLElement) {
    const on = list.querySelector<HTMLElement>('[aria-current="true"]');
    if (on) list.scrollTop += Math.max(0, on.getBoundingClientRect().bottom - list.getBoundingClientRect().bottom + 24);
  }
  /** The page scrolls so that this card begins right below the bar. */
  const bring = () => {
    const bar = document.querySelector(".who")?.getBoundingClientRect().bottom ?? 0, top = deck?.getBoundingClientRect().top ?? 0;
    if (top < bar) scrollBy({ top: top - bar - 16, behavior: moves() ? "smooth" : "auto" });
  };
  const pick = (k: string) => ((picked = k), void tick().then(bring));
  function settle(k: string) {
    // The next one comes at once; the server's word follows.
    const i = all.findIndex((d) => key(d) === k), next = all[i + 1] ?? all[i - 1];
    gone = [...gone, k];
    picked = next && next !== all[0] ? key(next) : "";
    const held = !document.activeElement || document.activeElement === document.body || deck?.contains(document.activeElement);
    void tick().then(() => {
      // Who works with the keyboard goes on with the next one.
      if (held) deck?.querySelector("article")?.focus({ preventScroll: true });
      bring(); // a shorter card would leave one looking below it
    });
    void today.again();
    setTimeout(() => (gone = gone.filter((x) => x !== k)), 5000); // it is still open after all
  }
  // What is settled stays away until the list knows it too. From then on it may come back, recalled or undone.
  $effect(() => {
    const open = new Set(v?.decisions.map(key));
    untrack(() => gone.some((x) => !open.has(x)) && (gone = gone.filter((x) => open.has(x))));
  });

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
      if (l.card) await call("postponeProposal", { id: l.card, until: new Date().toISOString() });
      else await api.recallAnswer({ message: l.message });
      tell(t(`Zurückgeholt. ${first(l.name)} hat nichts bekommen.`, `Recalled. ${first(l.name)} got nothing.`));
      await today.again();
    });

  const hour = new Date().getHours();
  const hello = $derived(`${hour < 5 ? t("Gute Nacht", "Good night") : hour < 11 ? t("Guten Morgen", "Good morning") : hour < 18 ? t("Hallo", "Hello") : t("Guten Abend", "Good evening")}${me.person.name ? ", " + first(me.person.name) : ""}`);
  const ready = $derived(all.filter((d) => d.card.kind === "sendAnswer").length);
  const headline = $derived.by(() => {
    if (!v) return "";
    if (!left) return v.waiting ? t("Ich kümmere mich gerade um alle, die warten.", "I am taking care of everyone who waits.") : t("Niemand wartet auf uns.", "Nobody is waiting for us.");
    const w = v.waiting;
    if (!w && all.every((d) => d.card.kind === "report")) return t("Ich habe etwas für dich nachgesehen.", "I looked something up for you.");
    if (!w) return left === 1 ? t("Eine Sache möchte ich dich fragen.", "There is one thing I want to ask you.") : t(`${num(left)} Dinge möchte ich dich fragen.`, `There are ${num(left)} things I want to ask you.`);
    return t(`${w === 1 ? "Ein Mensch wartet" : `${num(w)} Menschen warten`}. ${ready ? (ready === 1 ? "Eine Antwort liegt" : `${num(ready)}\u00a0Antworten liegen`) + " bereit." : "Ich brauche dich."}`, `${w === 1 ? "One person is" : `${num(w)} people are`} waiting. ${ready ? (ready === 1 ? "One answer is" : `${num(ready)}\u00a0answers are`) + " ready." : "I need you."}`);
  });
  const lead = $derived.by(() => {
    if (!v) return "";
    const s: string[] = [];
    if (v.waiting && v.longest && clock - +new Date(v.longest) > 6e5) s.push(t(`Am längsten wartet jemand seit ${spanOf(v.longest, clock)}.`, `The longest wait is ${spanOf(v.longest, clock)}.`));
    if (v.day.alone) s.push(t(`Heute habe ich ${v.day.alone === 1 ? "eine Anfrage" : `${num(v.day.alone)} Anfragen`} schon allein beantwortet.`, `Today I already answered ${v.day.alone === 1 ? "one request" : `${num(v.day.alone)} requests`} by myself.`));
    else if (v.week.alone) s.push(t(`In den letzten sieben Tagen habe ich ${num(v.week.alone)} Anfragen allein beantwortet.`, `In the last seven days I answered ${num(v.week.alone)} requests by myself.`));
    return s.join(" ");
  });
  const share = $derived(v && v.week.alone + v.week.byUs ? Math.round((100 * v.week.alone) / (v.week.alone + v.week.byUs)) : 0);
  let asks = $state<boolean>();
  const reading = $derived(v?.boxes.find((b) => b.learned?.state === "reading"));
  const fresh = $derived(!!v && !v.boxes.length && !v.waiting && !v.decisions.length && !v.lately.length && !v.week.came);
</script>

{#if fresh}<First {me} drafts={v!.drafts} again={today.again} />
{:else}
  <div class="page">
    <header class="head">
      <p class="eyebrow">{hello}</p>
      {#if v}<h1 class="headline long">{headline}</h1>
        {#if lead}<p class="lead">{lead}</p>{/if}{:else if !today.fault}<div class="wait" style:height="56px" style:max-width="520px"></div>{/if}
    </header>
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
          {#key nowKey}
            <section class="card top" class:ready={!!now.card.id}>
              {#if now.card.kind === "report"}<Proposal p={now.card} again={() => settle(nowKey!)} />
              {:else}<Card d={now} people={people.value?.people} gone={() => settle(nowKey!)} />{/if}
            </section>
          {/key}
        </div>
        {#if all.length > 1}
          <aside aria-label={t("Der Reihe nach", "In order")}>
            <h2 class="ct">{t("Der Reihe nach", "In order")}<span class="end">{num(left)}</span></h2>
            <ul class="queue" use:more={"y"} use:reach>
              {#each all as d (key(d))}
                <li>
                  <button class="row" class:on={d === now} aria-current={d === now} onclick={() => pick(key(d))}>
                    {#if d.request}<Avatar name={d.request.name} size={32} />{:else}<span class="ic"><Icon name={signs[d.card.kind] ?? "ai"} size={16} /></span>{/if}
                    <span class="mid"><span class="cut b1">{d.request ? d.request.gist || d.request.subject : d.card.title}</span><small class="cut">{needs(d)}{#if d.request?.waitsSince}, {since(d.request.waitsSince, clock)}{/if}</small></span>
                    {#if d.request?.urgent}<span class="hot" title={d.request.urgentWhy || t("Eilt", "Urgent")}></span>{/if}
                  </button>
                </li>
              {/each}
              {#if v?.more}<li><a class="row" href="/requests"><span class="mid small t2">{t(`Noch ${v.more} mehr`, `${v.more} more`)}</span></a></li>{/if}
            </ul>
          </aside>
        {/if}
      </div>
    {:else if v && v.thinks && !v.drafts && !reading && asks === false}
      <section class="card"><Empty mood="happy" title={t("Für dich ist nichts zu tun.", "There is nothing for you to do.")} text={t("Was hereinkommt, beantworte ich. Wenn ich dich brauche, steht es hier.", "I answer what comes in. When I need you, it stands here.")} /></section>
    {/if}

    {#if v && !reading}<Next {v} again={today.again} bind:first={asks} />{/if}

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
        {#if v.days.some((d) => d.alone || d.byUs)}<section class="card">
          <h2 class="ct"><Icon name="ai" />{v.week.alone ? t("Ohne dich erledigt", "Done without you") : t("Gemeinsam beantwortet", "Answered together")}<span class="end">{t("7 Tage", "7 days")}</span></h2>
          <p class="t-num">{v.week.alone ? `${share} %` : num(v.week.byUs)}</p>
          <p class="t2 under">{#if !v.week.alone}{t("Ich schreibe, einer von euch liest. Was ich sicher kann, übernehme ich allein, sobald du es mir bei einem Thema erlaubst.", "I write, one of you reads. What I can do safely I take on alone, as soon as you allow me to in a topic.")}{:else}{t(`${num(v.week.alone)} von ${num(v.week.alone + v.week.byUs)} Antworten gab ich allein.`, `I gave ${num(v.week.alone)} of ${num(v.week.alone + v.week.byUs)} answers by myself.`)}{/if}{#if v.week.minutes >= 0}{" "}{t(`Die erste Antwort kommt meist nach ${span(v.week.minutes)}.`, `The first answer usually comes after ${span(v.week.minutes)}.`)}{/if}{#if v.week.served}{" "}{t(`${v.week.served === 1 ? "Ein Mensch fand" : `${num(v.week.served)} Menschen fanden`} die Antwort schon auf eurer Seite.`, `${v.week.served === 1 ? "One person" : `${num(v.week.served)} people`} found the answer on your page already.`)}{/if}{#if v.week.read}{" "}{over(v.week.read, v.week.wrong)}{/if}</p>
          <Bars days={v.days} />
          <dl class="nums">
            <div><dd>{num(v.week.came)}</dd><dt>{many(v.week.came, t("Anfrage kam", "request came"), t("Anfragen kamen", "requests came"))}</dt></div>
            <div><dd>{num(v.week.changed)}</dd><dt>{t("habt ihr vorher geändert", "you changed first")}</dt></div>
            {#if v.week.helped + v.week.not}<div><dd>{num(v.week.helped)}<span class="mute">{t(` von ${num(v.week.helped + v.week.not)}`, ` of ${num(v.week.helped + v.week.not)}`)}</span></dd><dt>{t("sagten: hat geholfen", "said: it helped")}</dt></div>{/if}
          </dl>
        </section>{/if}
        <div class="stack">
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
              <h2 class="ct"><Icon name="check" />{t("Zuletzt allein beantwortet", "Answered alone lately")}</h2>
              <ul class="rows">
                {#each v.lately.slice(0, 6) as l, i (i)}
                  <li><a class="row" href="/requests/{l.request}"><Avatar name={l.name} size={32} /><span class="mid"><span class="cut b1">{l.gist}</span><small class="cut">{l.topic}, {ago(l.at)}</small></span>{#if l.happy > 0}<span class="tag"><Icon name="check" size={12} />{t("Hat geholfen", "Helped")}</span>{/if}</a></li>
                {/each}
              </ul>
              {#if v.aside}<p class="small mute foot">{t(`Dazu ${v.aside === 1 ? "eine Mail" : `${v.aside} Mails`} beiseitegelegt, Werbung und Automatisches.`, `Also set aside ${v.aside === 1 ? "one mail" : `${v.aside} mails`}, ads and automatic ones.`)} <a class="lk" href="/requests?show=aside">{t("Ansehen", "See them")}</a></p>{/if}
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
          {#if v.drafts}
            <Drafts many={v.drafts} />
          {/if}
        </div>
      </div>
    {/if}
  </div>
{/if}

<style>
  .headline {
    max-width: none;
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
    animation: deal 0.42s var(--ease) both !important;
  }
  @keyframes deal {
    from {
      opacity: 0;
      transform: translateY(14px) scale(0.985);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .top {
      animation: none !important;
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

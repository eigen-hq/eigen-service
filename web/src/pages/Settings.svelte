<script lang="ts">
  // How the agent works here: where it reads, how it writes, what it knows
  // about the company, and the page where customers ask.
  import { data, Doing, num, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Privacy from "@cell/app/Privacy.svelte";
  import Routines from "@cell/app/Routines.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { api } from "../api.ts";
  import Boxes from "../Boxes.svelte";
  import Face from "../Face.svelte";
  import Never from "../Never.svelte";
  import Open from "../Open.svelte";
  let { me }: { me: Me } = $props();
  const house = data(() => api.getHouse(), ["house"]);
  const h = $derived(house.value);
  let about = $state(""), voice = $state(""), site = $state(""), hello = $state(""), privacy = $state(""), imprint = $state(""), phone = $state(""), name = $state(""), was: typeof h;
  // What one is typing stays when something else on this page changes.
  $effect(() => {
    if (!h) return;
    const now = h, old = was;
    was = now;
    untrack(() => {
      const next = (mine: string, of: "about" | "voice" | "website" | "hello" | "privacy" | "imprint" | "phone" | "name") => (!old || mine === (old[of] ?? "") ? (now[of] ?? "") : mine);
      [name, about, voice, site, hello, privacy, imprint, phone] = [next(name, "name"), next(about, "about"), next(voice, "voice"), next(site, "website"), next(hello, "hello"), next(privacy, "privacy"), next(imprint, "imprint"), next(phone, "phone")];
    });
  });
  const doing = new Doing(), reading = new Doing();
  // Whoever finds the word for it in an address (/settings#never) is led there once it stands on the page.
  $effect(() => {
    if (h && location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView({ block: "start" });
  });
  let opening = $state(false);
  /** Nothing is missing: then a press opens it at once. */
  const whole = $derived(!!h?.name && !!h.imprint && !!h.privacy);
  const turn = () => (h!.page ? save({ page: false }, t("Die Seite ist zu.", "The page is closed.")) : whole ? save({ page: true }, t("Die Seite ist offen.", "The page is open.")) : (opening = !opening));
  const call = () => doing.do(async () => (await api.changeHouse({ name: name.trim() }), tell(t(`Gut, ihr heißt ${name.trim()}.`, `Good, you are called ${name.trim()}.`)), await house.again()), true);
  const save = (x: Parameters<typeof api.changeHouse>[0], did = t("Gemerkt.", "Kept in mind.")) => doing.do(async () => (await api.changeHouse(x), tell(did, { undo: true }), await house.again()), true);
  const read = () => reading.do(async () => (await api.readWebsite({ url: site.trim() }), tell(t("Ich lese sie. Was ich finde, steht gleich unter Themen.", "I am reading it. What I find will stand under Topics.")), await house.again()), true);
  const link = location.origin + "/ask";
  // One line for the company's website, and one address for the assistants people have ask for them.
  const embed = `<script src="${location.origin}/ask.js" async><\/script>`;
  let copied = $state("");
  const copy = async (x: string) => (await navigator.clipboard.writeText(x), (copied = x), setTimeout(() => (copied = ""), 1600));
  const soon = (hours: number) => doing.do(async () => (await api.tellWhoWaits({ hours }), tell(hours ? t(`Gut. Wer ${hours} Stunden wartet, hört von mir, dass jemand dran ist.`, `Good. Whoever waits ${hours} hours hears from me that someone is on it.`) : t("Gut, dann schreibe ich nichts zwischendurch.", "All right, I write nothing in between."), { undo: true }), await house.again()), true);
  let months = $state<number>(), old = $state<number>(), keeping = $derived(h?.keep ?? 0);
  const choose = async (n: number) => {
    [months, old] = [n, undefined];
    old = (await api.countOld({ months: n }).catch(() => undefined))?.requests;
  };
  const keep = () => doing.do(async () => (await api.forgetAfter({ months: months! }), tell(months ? t(`Erledigtes lösche ich nach ${months} Monaten.`, `I delete what is settled after ${months} months.`) : t("Ich lösche nichts mehr von selbst.", "I delete nothing by myself any more.")), (months = undefined), await house.again()), true);
  const tones: [string, string][] = [
    [t("Per Sie, freundlich und knapp", "Polite and brief"), t("Wir schreiben per Sie, freundlich und knapp, ohne Floskeln.", "We write politely and briefly, without set phrases.")],
    [t("Per Du, locker", "Casual, first names"), t("Wir duzen, schreiben locker und kurz, wie unter Bekannten.", "We use first names and write casually and briefly, like among friends.")],
    [t("Herzlich und ausführlich", "Warm and thorough"), t("Wir schreiben herzlich und nehmen uns Zeit, alles zu erklären.", "We write warmly and take the time to explain everything.")],
  ];
</script>

<div class="page">
  <header class="head"><h1 class="headline long">{t("Wo ich lese, wie ich schreibe", "Where I read, how I write")}</h1><p class="lead">{t("Das meiste lerne ich nebenbei. Hier kannst du nachsehen und es ändern, oder du sagst es mir unten in einem Satz.", "I learn most of it along the way. Here you can look it up and change it, or tell me below in a sentence.")}</p></header>
  <section class="card">
    <h2 class="ct"><Icon name="mail" />{t("Hierhin schreiben Kunden", "Customers write here")}</h2>
    <Boxes {me} />
  </section>
  {#if house.fault && !h}<section class="card"><Fault fault={house.fault} again={house.again} /></section>
  {:else if !h}<div class="wait" style:height="260px"></div>
  {:else}
    <div class="grid2">
      <section class="card form">
        <h2 class="ct"><Icon name="write" />{t("So schreibe ich", "How I write")}</h2>
        <div class="tones">{#each tones as [l, v] (l)}<button class="b" aria-pressed={voice === v} disabled={doing.now} onclick={() => voice !== v && ((voice = v), save({ voice }, t("Gut, so schreibe ich ab jetzt.", "Good, I write like this from now on.")))}>{l}</button>{/each}</div>
        <label class="field"><span>{t("In euren Worten", "In your words")}</span><textarea bind:value={voice} placeholder={t("Wir duzen, sind freundlich und kommen schnell zum Punkt. Wir sagen Rad, nicht Fahrrad.", "We are friendly and get to the point. We say bike, not bicycle.")}></textarea></label>
        {#if voice !== h.voice && !doing.now}<div class="acts"><button class="b p l" disabled={doing.now} onclick={() => save({ voice })}>{t("Merken", "Keep it")}</button><button class="b l" onclick={() => (voice = h.voice)}>{t("Verwerfen", "Discard")}</button></div>{/if}
      </section>
      <section class="card form">
        <h2 class="ct"><Icon name="home" />{t("Das seid ihr", "This is you")}</h2>
        <label class="field"><span>{t("So heißt ihr", "What you are called")}</span><input bind:value={name} autocomplete="organization" maxlength="120" onchange={() => name.trim() !== (h.name ?? "") && call()} /></label>
        <label class="field"><span>{t("Was macht ihr?", "What do you do?")}</span><textarea bind:value={about} placeholder={t("Fahrradladen mit Werkstatt in Leipzig, seit 1998", "Bike shop with a workshop in Leeds, since 1998")}></textarea></label>
        {#if about !== h.about && !doing.now}<div class="acts"><button class="b p l" disabled={doing.now} onclick={() => save({ about })}>{t("Merken", "Keep it")}</button><button class="b l" onclick={() => (about = h.about)}>{t("Verwerfen", "Discard")}</button></div>{/if}
        <form class="site" onsubmit={(e) => (e.preventDefault(), site.trim() && void read())}><label class="field"><span>{t("Website, dort lese ich Preise und Zeiten nach", "Website, where I look up prices and hours")}</span><input bind:value={site} inputmode="url" placeholder="example.com" /></label><button class="b l" disabled={!site.trim() || reading.now}>{h.website && h.website === site ? t("Neu lesen", "Read again") : t("Lies sie", "Read it")}</button></form>
        {#if reading.fault}<Fault fault={reading.fault} small />{/if}
      </section>
    </div>
    <Never house={h} again={house.again} />
    <section class="card form">
      <h2 class="ct"><Icon name="globe" />{t("Eine Seite, auf der Kunden fragen", "A page where customers ask")}<button class="sw end" role="switch" aria-checked={h.page} aria-label={t("Seite für Kunden", "Page for customers")} disabled={doing.now} onclick={turn}></button></h2>
      <p class="t2">{h.page ? t("Verlinke sie auf eurer Website. Wer dort fragt, sieht die Antwort gleich auf der Seite und bekommt sie auch per Mail.", "Link it on your website. Whoever asks there sees the answer right on the page and gets it by mail too.") : t("Kunden stellen dort ihre Frage und bekommen die Antwort sofort, wenn ich sie allein geben darf. Sonst kommt sie per Mail.", "Customers ask their question there and get the answer at once when I may give it alone. Otherwise it comes by mail.")}</p>
      {#if opening && !h.page}<Open house={h} again={house.again} onclose={() => (opening = false)} />{/if}
      {#if h.page}
        {#snippet line(x: string, open = false)}<div class="link"><code class="cut">{x}</code><button class="b" onclick={() => copy(x)}><Icon name={copied === x ? "check" : "copy"} size={14} />{copied === x ? t("Kopiert", "Copied") : t("Kopieren", "Copy")}</button>{#if open}<a class="b" href="/ask" target="_blank" rel="noreferrer"><Icon name="out" size={14} />{t("Ansehen", "Look at it")}</a>{/if}</div>{/snippet}
        {@render line(link, true)}
        <div class="way"><p class="b1">{t("So sieht sie aus", "This is how it looks")}</p><Face house={h} name={h.name ?? me.company} again={house.again} /></div>
        <div class="two"><label class="field"><span>{t("Begrüßung", "Greeting")}</span><input bind:value={hello} placeholder={t("Wie können wir helfen?", "How can we help?")} onchange={() => save({ hello })} /></label><label class="field"><span>{t("Telefon, für alle, die lieber anrufen", "Phone, for those who would rather call")}</span><input bind:value={phone} type="tel" autocomplete="off" placeholder={t("Leer: steht nicht auf der Seite", "Empty: not on the page")} onchange={() => save({ phone })} /></label></div>
        <div class="two"><label class="field"><span>{t("Eure Datenschutzerklärung", "Your privacy notice")}</span><input bind:value={privacy} inputmode="url" placeholder="example.com/privacy" onchange={() => save({ privacy })} /></label><label class="field"><span>{t("Euer Impressum", "Your imprint")}</span><input bind:value={imprint} inputmode="url" placeholder="example.com/imprint" onchange={() => save({ imprint })} /></label></div>
        {#if !h.imprint || !h.privacy}<p class="small lacks"><Icon name="warn" size={16} /><span>{!h.imprint && !h.privacy ? t("Impressum und Datenschutzerklärung fehlen noch auf der Seite.", "The imprint and the privacy notice are still missing on the page.") : !h.imprint ? t("Das Impressum fehlt noch auf der Seite.", "The imprint is still missing on the page.") : t("Die Datenschutzerklärung fehlt noch auf der Seite.", "The privacy notice is still missing on the page.")}</span></p>{/if}
        <p class="small t2">{t("Beides verlinke ich unten auf der Seite. Wenn ich eure Website lese, finde ich es meist selbst. Was mit den Angaben der Kunden geschieht, steht dort schon in einfachen Worten.", "I link both at the bottom of the page. When I read your website I usually find them myself. What happens with customers' data stands there already, in plain words.")}</p>
        <details class="for">
          <summary><Icon name="caret" size={14} /><span class="b1">{t("Für den Menschen, der eure Website betreut", "For whoever looks after your website")}</span><span class="small t2">{t("Zwei Zeilen zum Weitergeben: ein Knopf auf jeder Seite und die Adresse für KI-Assistenten.", "Two lines to pass on: a button on every page, and the address for AI assistants.")}</span></summary>
          <div class="way"><p class="b1">{t("Als Knopf auf eurer Website", "As a button on your website")}</p><p class="small t2">{t("Diese Zeile kommt in die Website, am besten kurz vor </body>. Dann steht unten rechts ein Knopf, der diese Seite öffnet. Er setzt keine Cookies und lädt nichts, bevor jemand ihn drückt. Nur wer dort gefragt hat und noch wartet, sieht am Knopf, dass die Antwort da ist.", "This line goes into the website, best right before </body>. Then a button at the bottom right opens this page. It sets no cookies and loads nothing before someone presses it. Only whoever asked there and still waits sees on the button that the answer is here.")}</p>{@render line(embed)}</div>
          <div class="way"><p class="b1">{t("Für die KI-Assistenten eurer Kunden", "For your customers' AI assistants")}</p><p class="small t2">{t("Über diese Adresse (MCP) finden sie eure Antworten und fragen für ihre Menschen nach. Sie sehen nur, was auch auf der Seite steht.", "Over this address (MCP) they find your answers and ask on behalf of their people. They see only what the page shows too.")}</p>{@render line(link + "/mcp")}</div>
        </details>
      {/if}
    </section>
    <section class="card form">
      <h2 class="ct"><Icon name="clock" />{t("Warten und Aufbewahren", "Waiting and keeping")}</h2>
      <div class="opt"><div><p class="b1">{t("Bescheid geben, wenn es dauert", "Say so when it takes longer")}</p><p class="small t2">{t("Wer so lange auf einen von euch wartet, bekommt einmal eine kurze Mail: Die Nachricht ist da, ein Mensch antwortet, und meist bis wann. Nie nachts. Nur wer von einer Gefahr schreibt, bekommt sie sofort, mit dem Rat, die Sache nicht weiter zu benutzen.", "Whoever waits this long for one of you gets one short mail: the message is here, a person answers, and mostly by when. Never at night. Only who writes of a danger gets it at once, with the advice to stop using the thing.")}</p></div><div class="seg" role="radiogroup" aria-label={t("Nach wie vielen Stunden", "After how many hours")}>{#each [0, 4, 8, 24] as n (n)}<button role="radio" aria-checked={h.soon === n} disabled={doing.now} onclick={() => soon(n)}>{n ? t(`${n} Std.`, `${n} h`) : t("Nie", "Never")}</button>{/each}{#if ![0, 4, 8, 24].includes(h.soon)}<button role="radio" aria-checked={true}>{t(`${h.soon} Std.`, `${h.soon} h`)}</button>{/if}</div></div>
      <div class="opt"><div><p class="b1">{t("Erledigtes löschen", "Delete what is settled")}</p><p class="small t2">{t("Drei Jahre lang kann noch jemand Ansprüche haben, danach braucht es meist niemand mehr. Was gar keine Anfrage war, etwa Werbung, geht nach 30 Tagen. Was ich gelernt habe, bleibt.", "For three years someone may still have a claim, after that hardly anyone needs it. What was no request at all, such as advertising, goes after 30 days. What I learned stays.")}</p></div><label class="field sel"><span class="hide">{t("Nach wie langer Zeit", "After how long")}</span><select value={keeping} disabled={!me.person.admin} onchange={(e) => (choose(Number(e.currentTarget.value)), (e.currentTarget.value = String(keeping)))}>{#each [0, 6, 12, 24, 36, 72] as n (n)}<option value={n}>{n === 0 ? t("Nie", "Never") : n === 6 ? t("Nach 6 Monaten", "After 6 months") : n === 12 ? t("Nach einem Jahr", "After a year") : t(`Nach ${n / 12} Jahren`, `After ${n / 12} years`)}</option>{/each}{#if ![0, 6, 12, 24, 36, 72].includes(keeping)}<option value={keeping}>{t(`Nach ${keeping} Monaten`, `After ${keeping} months`)}</option>{/if}</select></label></div>
    </section>
    <Privacy />
    <section class="card form" id="routines">
      <h2 class="ct"><Icon name="ai" />{t("Feste Aufträge", "Standing orders")}</h2>
      <p class="t2">{t("Das mache ich für dich von selbst, immer wieder. Was ich finde, liegt dann auf Heute, und nur du siehst es.", "I do this for you by myself, again and again. What I find is then on Today, and only you see it.")}</p>
      <Routines ideas={[t("Sag mir jeden Montag um 8, worüber sich Kunden letzte Woche geärgert haben", "Tell me every Monday at 8 what customers were annoyed about last week"), t("Jeden Freitag um 15 Uhr: Wer wartet noch, und worauf?", "Every Friday at 3 pm: who is still waiting, and for what?"), t("Am 1. jedes Monats: Wie viele Anfragen kamen, und was hast du allein beantwortet?", "On the 1st of every month: how many requests came, and what did you answer alone?")]} />
    </section>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  {/if}
</div>

{#if months !== undefined}
  <Sheet title={months ? t("Erledigtes für immer löschen?", "Delete what is settled for good?") : t("Nichts mehr löschen?", "Stop deleting?")} onclose={() => (months = undefined)}>
    <p class="t2">{months ? t(`Anfragen, die seit über ${months} Monaten erledigt sind, lösche ich mit ihren Dateien. ${old ? `Gleich heute ${old === 1 ? "ist es eine" : `sind es ${num(old)}`}. ` : old === 0 ? "Heute ist noch keine so alt. " : ""}Das lässt sich nicht zurücknehmen. Die Mails im Postfach bleiben.`, `I delete requests that were settled more than ${months} months ago with their files. ${old ? `Today that is ${old === 1 ? "one" : num(old)}. ` : old === 0 ? "Today none is that old yet. " : ""}This cannot be undone. The mails in the mailbox stay.`) : t("Alles bleibt dann hier, bis ihr es selbst löscht.", "Everything then stays here until you delete it yourselves.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {#snippet foot()}<button class="b p l" disabled={doing.now} onclick={keep}>{months ? t("Ja, so löschen", "Yes, delete like that") : t("Ja, alles behalten", "Yes, keep everything")}</button><button class="b l" onclick={() => (months = undefined)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .form {
    display: grid;
    gap: 14px;
    align-content: start;
  }
  .ct {
    margin-bottom: 0;
  }
  .page > section:first-of-type .ct {
    margin-bottom: 12px;
  }
  .tones {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .tones [aria-pressed="true"] {
    background: var(--ink) !important;
    color: var(--bg-page);
  }
  .site {
    display: flex;
    align-items: flex-end;
    gap: 8px;
  }
  .site .field {
    flex: 1;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
    gap: 14px;
  }
  .way {
    display: grid;
    gap: 6px;
    padding-top: 14px;
    border-top: 1px solid var(--hl);
    line-height: 1.45;
  }
  .way .small,
  .opt .small {
    max-width: 72ch;
  }
  .b1 {
    font-weight: 600;
  }
  .opt {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 24px;
    line-height: 1.45;
  }
  /* A line of its own, so nobody takes it for the edge of the field below it. */
  .opt + .opt::before {
    content: "";
    flex: 1 0 100%;
    height: 1px;
    margin-bottom: 4px;
    background: var(--hl);
  }
  .opt > div:first-child {
    flex: 1 1 320px;
  }
  .hide {
    position: absolute;
    clip-path: inset(50%);
  }
  .sel {
    flex: 0 0 200px;
  }
  .lacks {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .lacks :global(svg) {
    flex: none;
    color: var(--warn);
  }
  .link {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .link code {
    flex: 0 1 auto;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  @media (max-width: 720px) {
    .link {
      flex-wrap: wrap;
    }
    .link code {
      flex-basis: 100%;
    }
  }
  .for {
    padding-top: 14px;
    border-top: 1px solid var(--hl);
  }
  .for .way {
    margin-top: 14px;
  }
  .for summary {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 2px 8px;
    align-items: center;
    cursor: pointer;
    list-style: none;
  }
  .for summary::-webkit-details-marker {
    display: none;
  }
  .for summary .small {
    grid-column: 2;
  }
  .for summary :global(svg) {
    transform: rotate(-90deg);
    transition: transform var(--d2) var(--ease);
  }
  .for[open] summary :global(svg) {
    transform: none;
  }
</style>

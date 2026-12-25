<script lang="ts">
  // How a question went on: what was said, who is next, and a way to write
  // on. It looks again by itself: often while the answer is written, seldom later.
  import { asFault, type Fault as Wrong } from "@cell/app/api";
  import Fault from "@cell/app/Fault.svelte";
  import { day, num, t, time } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick, untrack } from "svelte";
  import Clip from "./Clip.svelte";
  import DoubtOf from "./Doubt.svelte";
  import { Files } from "./files.svelte.ts";
  import { draft, last as kept } from "./keep.ts";
  import { answers, arrived, get, once, parts, patient, say, waits, whenBack, type Asked, type Doubt } from "./net.ts";
  import Without from "./Without.svelte";

  let { token, anew, led = false, open = true, company = $bindable(""), headline = $bindable("") }: { token: string; anew: () => void; /** One came here from another view of this page. */ led?: boolean; /** Someone can see it: the corner of a website may be shut. */ open?: boolean; company?: string; headline?: string } = $props();
  type Want = { happy?: number; person?: boolean; email?: string; sure?: boolean };
  const had = draft.get(untrack(() => token));
  let asked = $state.raw<Asked>(), fault = $state.raw<Wrong>(), busy = $state(false);
  let more = $state(had.text ?? ""), other = $state(""), form = $state<"" | "why" | "address">(""), moved = $state(false);
  let head1 = $state<HTMLElement>(), list = $state<HTMLElement>(), field = $state<HTMLTextAreaElement>(), place = $state<HTMLInputElement>();
  let want = $state.raw<Want>(), without = $state(false); // what was pressed and has not arrived; and that a file would stay behind
  const files = new Files(had.files), MOST = 20000; // as the server takes it
  $effect(() => draft.put(token, { text: more, files: files.list.filter((x) => x.key).map(({ name, key }) => ({ name, key })) }));

  // The top of what was said last comes to where one looks, unless it stands there already.
  let fresh = $state(false), still = true; // still: they are where the page put them
  const newest = () => list?.querySelector<HTMLElement>(":scope > .said:last-of-type, :scope > .said:has(+ .think)");
  const seen = () => (newest()?.getBoundingClientRect().top ?? 0) < innerHeight * 0.7;
  function bring(at = newest()) {
    fresh = false;
    still = true;
    if (!at) return;
    const { top, bottom } = at.getBoundingClientRect(), edge = parseFloat(getComputedStyle(at).scrollMarginTop);
    if (top >= edge - 8 && (bottom <= innerHeight || top < innerHeight / 2)) return;
    at.scrollIntoView({ block: "start", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  }
  /** Whoever writes, or reads further up, stays where they are and is told. */
  const elsewhere = () => (document.activeElement === field && !!more.trim()) || (document.activeElement === place && !!other.trim()) || (!still && (list?.lastElementChild?.getBoundingClientRect().top ?? 0) > innerHeight);

  const stuck = $derived(!!want && (fault?.code === "away" || (without && !files.stays)));
  let looks = 0, turn = 0, wait: ReturnType<typeof setTimeout>, on = true;
  async function look() {
    clearTimeout(wait);
    const me = ++turn;
    try {
      const a = await get<Asked>("at/" + token);
      if (!on || me !== turn) return; // something newer is here, or on its way
      const began = !asked, news = !began && answers(asked!) < answers(a), away = news && elsewhere();
      asked = a;
      company = a.company;
      if (began && led) void tick().then(() => head1?.focus({ preventScroll: true }));
      if (began ? a.turns.at(-1)?.mine === false : news) void tick().then(() => (away ? (fresh = !seen()) : bring()));
      if (stuck && !busy) onward(a);
    } catch (e) {
      if (!on || me !== turn) return;
      if (!asked) fault = asFault(e);
      if (asFault(e).status === 404) return kept.drop(token);
    }
    looks++;
    later();
  }
  function later() {
    clearTimeout(wait);
    // A corner nobody looks at asks seldom, and not at all once the answer is there.
    const s = !open ? (asked?.state === "people" ? 60 : asked?.state === "working" ? 10 : 0) : asked?.state === "working" ? Math.min(10, 1.5 + looks / 8) : 25;
    if (s && on && !document.hidden) wait = setTimeout(look, s * 1000);
  }
  $effect(() => {
    void open;
    untrack(() => ((looks = 0), void look()));
    const back = () => !document.hidden && void look();
    document.addEventListener("visibilitychange", back);
    return () => (clearTimeout(wait), document.removeEventListener("visibilitychange", back));
  });
  $effect(() => () => ((on = false), clearTimeout(wait)));

  // What they have read, and whether something is still to come: for this device, and for the button on a website.
  $effect(() => {
    if (!asked) return;
    const l = kept.get(), n = answers(asked), to = waits(asked), sees = open && !document.hidden;
    if (l?.token !== token) return void (l || say({ ask: "state", waits: false, news: false })); // another one is the last
    if (sees) (asked.happy > 0 && !to) || asked.state === "done" ? kept.drop(token) : kept.put(token, n, to);
    say({ ask: "state", waits: to, news: !sees && n > l.seen });
  });

  let gone: { text: string; files: string[]; mine: number } | undefined; // what left with it, and maybe got there
  let doubt = $state.raw<Doubt & { at: string }>();
  const mine = (a?: Asked) => a?.turns.filter((x) => x.mine) ?? [];
  /** What leaves is what stands here at that moment, with every file still on its way. What one types meanwhile stays. */
  async function tell(w: Want) {
    if (busy) return;
    want = w;
    busy = true;
    doubt = undefined;
    if (fault?.code !== "away") fault = undefined;
    try {
      let body: Want & { text?: string; files?: string[] } = w;
      if (!w.email && !((w.happy ?? 0) > 0)) {
        await files.settled();
        if ((without = files.bad.length > 0)) return void (fault = undefined);
        if (!more.trim() && !files.keys.length && !w.person && !w.happy) return void (want = undefined);
        gone = { text: more, files: files.keys, mine: mine(asked).length };
        body = { ...w, text: more, files: files.keys };
      }
      const me = ++turn, a = await get<Asked | Doubt>("at/" + token, once(body, JSON.stringify([w, body.text]))).catch(patient);
      fault = want = undefined;
      if (!("turns" in a)) return void (doubt = { at: w.email!, ...a });
      settle();
      const said = asked!.turns.length < a.turns.length;
      if (me === turn) asked = a;
      if ((moved = !!w.email)) other = "";
      form = "";
      looks = 0;
      await tick();
      if (w.person || w.happy || w.email) head1?.focus({ preventScroll: true }); // the button is gone, and the headline says what now
      if ((w.happy ?? 0) > 0) head1?.scrollIntoView({ block: "nearest" });
      else if (said) bring();
    } catch (x) {
      fault = asFault(x);
      if (fault.code !== "away") want = undefined;
      if (fault.code === "file-gone") files.clear();
    } finally {
      busy = false;
      later();
    }
  }
  function settle() {
    if (gone && more.startsWith(gone.text)) more = more.slice(gone.text.length).trimStart();
    if (gone) files.clear(gone.files);
    gone = undefined;
    arrived();
  }
  /** The way is there again. Our word may have arrived and only theirs got lost: then it stands there already. */
  function onward(a: Asked) {
    const m = mine(a);
    fault = undefined;
    if (!gone?.text.trim() || m.length <= gone.mine || m.at(-1)!.text !== gone.text.trim()) return void tell(want!);
    settle();
    want = undefined;
    form = "";
    if (files.list.length) void tell({}); // a photo put there since
  }
  $effect(() => (stuck ? whenBack(() => void look()) : undefined));
  const send = () => more.length <= MOST && (why || more.trim() || files.list.length) && void tell(why ? { happy: -1 } : {});
  const move = (email: string, sure = false) => email.trim() && void tell({ email: email.trim(), sure });
  async function show(x: typeof form) {
    form = x;
    await tick();
    (x === "address" ? place : field)?.focus();
  }

  const last = $derived(asked?.turns.at(-1)), wait4 = $derived(!!asked && waits(asked));
  /** A person of ours wrote last: nobody judges that, one writes back. */
  const person = $derived(!!last && !last.mine && !last.ai);
  // Whoever wrote a mail comes here from its last line: did it help, or rather a person?
  const judge = $derived(!!asked && !asked.shut && asked.state === "answered" && !asked.happy && !asked.rang && (asked.byMail ? !last?.mine : !!last?.ai));
  /** They say what was missing. */
  const why = $derived(form === "why" && judge);
  const head = $derived(
    !asked ? ""
      : asked.shut ? (wait4 ? t("Die Antwort kommt per Mail.", "The answer comes by mail.") : t("Unsere Antwort ist in der Mail.", "Our answer is in the mail."))
      : asked.state === "working" ? t("Moment, ich lese nach.", "One moment, I am looking it up.")
      : asked.state === "people" ? (person && last!.by ? t(`${last!.by} ist dran.`, `${last!.by} is on it.`) : t("Das beantwortet ein Mensch.", "A person answers this."))
      : asked.happy > 0 ? t("Schön, dass es geholfen hat.", "Good to hear it helped.")
      : asked.rang ? t("Wir haben telefoniert.", "We talked on the phone.")
      : person ? (last!.by ? t(`${last!.by} hat geschrieben.`, `${last!.by} has written.`) : t("Wir haben geschrieben.", "We have written."))
      : asked.byMail && judge ? t("Hat unsere Antwort geholfen?", "Did our answer help?")
      : last && !last.mine ? t("Hier ist die Antwort.", "Here is the answer.") : t("Danke, das ist angekommen.", "Thank you, it arrived."),
  );
  $effect(() => void (headline = head));
  const mail = $derived(asked?.mail?.replace("…", "…\u2060")); // it does not break there
  /** Where it will be, and by when. */
  const where = $derived(!asked ? "" : asked.phone ? t(`Wir rufen an: ${asked.phone}.`, `We will call: ${asked.phone}.`) : asked.byMail ? t(`Die Antwort kommt per Mail an ${mail}.`, `The answer comes by mail to ${mail}.`) : asked.mail ? t(`Die Antwort erscheint hier und geht an ${mail}.`, `The answer appears here and goes to ${mail}.`) : t("Die Antwort erscheint hier.", "The answer appears here."));
  const when = $derived(asked?.late ? t(" Es dauert länger als sonst, die Frage liegt weiter bei uns.", " It takes longer than usual, the question is still with us.") : asked?.usually ? (asked.phone ? t(` Meist ${asked.usually}.`, ` Mostly ${asked.usually}.`) : t(` Meist kommt sie ${asked.usually}.`, ` It mostly comes ${asked.usually}.`)) : "");
  const by = (x: Asked["turns"][number]) => (x.mine ? t("Gefragt", "Asked") : x.ai ? t("Beantwortet von unserer KI", "Answered by our AI") : x.by && company ? t(`${x.by} von ${company}`, `${x.by} from ${company}`) : x.by || company || t("Von uns", "From us"));
</script>

<svelte:window onscroll={() => fresh && seen() && (fresh = false)} onpointerdown={() => (still = false)} onwheel={() => (still = false)} onkeydown={() => (still = false)} />
{#snippet address()}
  <form novalidate onsubmit={(e) => (e.preventDefault(), move(other))}>
    <div class="more"><input class="in" type="email" autocomplete="email" bind:this={place} bind:value={other} placeholder={t("Richtige Mailadresse", "The right mail address")} aria-label={t("Richtige Mailadresse", "The right mail address")} /><button class="b p l" disabled={!other.trim() || busy}>{asked?.lost ? t("Dorthin senden", "Send it there") : t("Ändern", "Change")}</button></div>
  </form>
{/snippet}
{#snippet asks()}
  {#if doubt && doubt.at === other.trim()}<DoubtOf {doubt} email={doubt.at} {busy} swap={(a) => ((other = a), move(a))} keep={() => move(other, true)} edit={() => ((doubt = undefined), place?.focus(), place?.select())} />{/if}
{/snippet}

{#if fault && !asked}<section class="card" data-seen><Fault {fault}><button class="b p" onclick={anew}>{t("Neue Frage stellen", "Ask a new question")}</button></Fault></section>
{:else if asked}
  <h1 tabindex="-1" bind:this={head1}>{head}</h1>
  {#if asked.byMail && !asked.turns.length && judge}<p class="t2 lead">{t("Sie steht in unserer Mail. Hier zeigen wir sie nicht, damit sie niemand sonst liest.", "It is in our mail. We do not show it here, so nobody else reads it.")}</p>{/if}
  {#if asked.shut}<p class="t2 lead">{t(`Sie geht an ${mail}. Hier zeigen wir sie nicht, damit sie niemand sonst liest. Fehlt noch etwas, genügt eine Antwort auf die Mail.`, `It goes to ${mail}. We do not show it here, so nobody else reads it. If something is missing, a reply to the mail is enough.`)}</p>{/if}
  <ol aria-live="polite" bind:this={list} onloadcapture={() => still && !led && last && !last.mine && bring()}>
    {#each asked.turns as x, i (i)}
      <li class="said" class:mine={x.mine}>
        <p class="by small">{by(x)}, {day(x.at)}, {time(x.at)}</p>
        <div class="bub">{#each x.mine ? [x.text] : parts(x.text) as p, k (k)}{#if k % 2}<a href={p} rel="noreferrer" target="_blank">{p}</a>{:else}{p}{/if}{/each}{#if x.files?.length}<ul class="files">{#each x.files as f (f.id)}{@const at = `/ask/api/at/${token}/file/${f.id}`}<li>{#if f.mime.startsWith("image/")}<a href={at} target="_blank" rel="noreferrer"><img src={at} alt={f.name} loading="lazy" /></a>{:else}<a class="file" href={at} target="_blank" rel="noreferrer"><Icon name="clip" size={14} />{f.name}</a>{/if}</li>{/each}</ul>{/if}</div>
      </li>
    {/each}
    {#if wait4 && !asked.shut}
      <li class="think"><Mascot mood={asked.state === "working" ? "think" : "listen"} size={44} /><p class="t2">{#if asked.state === "working"}{t("Das dauert meist unter einer Minute. Die Antwort kommt auch per Mail, die Seite kann also zu.", "It usually takes less than a minute. The answer comes by mail too, so the page can be closed.")}{:else}{where}{when}{/if}{#if asked.unsent && asked.mail && form !== "address"}{" "}<button type="button" class="lk" onclick={() => show("address")}>{t("Adresse ändern", "Change the address")}</button>{/if}</p></li>
    {/if}
  </ol>
  {#if form === "address" && asked.unsent && !asked.shut}
    <div class="put">
      <p class="b1">{t("Wohin soll die Antwort?", "Where should the answer go?")}</p>
      {@render address()}
      {@render asks()}
    </div>
  {/if}
  {#if judge && !why}
    <div class="acts judge">
      <button class={["b l", !asked.lost && "p"]} disabled={busy} onclick={() => tell({ happy: 1 })}><Icon name="check" size={14} />{t("Das hat geholfen", "That helped")}</button>
      <button class="b l" disabled={busy} onclick={() => show("why")}>{t("Das hat nicht geholfen", "That did not help")}</button>
      <button class="lk small" disabled={busy} onclick={() => tell({ person: true })}>{t("Lieber mit einem Menschen", "Rather a person")}</button>
    </div>
  {/if}
  {#if asked.lost && !asked.shut}
    <div class="lost">
      <Mascot mood="worry" size={44} />
      <div>
        <p class="b1">{t(`Unsere Mail an ${mail} kam nicht an.`, `Our mail to ${mail} did not arrive.`)}</p>
        <p class="t2">{t("Die Antwort steht hier. An die richtige Adresse geht sie noch einmal.", "The answer is here. It goes to the right address once more.")}</p>
        {@render address()}
      </div>
    </div>
    {@render asks()}
  {:else if moved}
    <p class="moved" role="status"><Icon name="check" size={16} />{t(`Danke. Die Antwort geht jetzt an ${mail}.`, `Thank you. The answer now goes to ${mail}.`)}</p>
  {/if}
  {#if fault}<Fault {fault} small />{/if}
  {#if !asked.shut}<form class="on" onsubmit={(e) => (e.preventDefault(), send())}>
    {#if why}<p><b class="b1">{t("Was fehlt noch?", "What is still missing?")}</b> <span class="t2">{t("Ein Mensch liest es und antwortet.", "A person reads it and answers.")}</span></p>{/if}
    <Clip {files} list />
    {#if without && files.bad.length}<Without {files} go={() => ((without = false), void tell(want ?? {}))} />{/if}
    {#if more.length > MOST}<p class="small long" role="status">{t(`Das sind ${num(more.length)} Zeichen, ${num(MOST)} gehen auf einmal. Der Rest passt als Datei dazu.`, `That is ${num(more.length)} characters, ${num(MOST)} work at once. The rest fits in as a file.`)}</p>{/if}
    <div class="more" class:why><textarea class="in" rows={why ? 3 : 1} bind:this={field} bind:value={more} onpaste={files.paste} onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && (e.preventDefault(), send())} placeholder={why ? t("Zum Beispiel: Es ging um das andere Rad.", "For example: it was about the other bike.") : person ? t("Zurückschreiben", "Write back") : t("Noch etwas dazu", "Something more")} aria-label={why ? t("Was fehlt noch?", "What is still missing?") : t("Noch etwas dazu schreiben", "Write something more")}></textarea><Clip {files} />{#if why}<button type="button" class="b l q" onclick={() => show("")}>{t("Zurück", "Back")}</button>{/if}<button class={["b l", why && "p"]} disabled={(!why && !more.trim() && !files.list.length) || more.length > MOST || busy}>{busy && files.busy ? t(`Lädt hoch, ${files.part} %`, `Uploading, ${files.part} %`) : why ? t("An einen Menschen", "To a person") : t("Senden", "Send")}</button></div>
  </form>{/if}
  <p class="small mute foot"><span>{t(`Anfrage ${asked.number}. Diese Seite sieht nur, wer den Link hat.`, `Request ${asked.number}. Only people with the link see this page.`)}</span><button class="lk" onclick={anew}>{t("Etwas anderes fragen", "Ask something else")}</button></p>
  {#if fresh}<button class="b p l new" onclick={() => bring()}>{t("Neue Antwort", "New answer")}<Icon name="arrow" size={14} /></button>{/if}
{:else}<div class="wait" style:height="220px"></div>{/if}

<style>
  h1:focus {
    outline: none;
  }
  .long {
    line-height: 1.45;
  }
  .lead {
    max-width: 48ch;
    line-height: 1.5;
  }
  ol {
    display: grid;
    gap: var(--s5);
  }
  ol:empty {
    display: none;
  }
  .said {
    min-width: 0;
    scroll-margin-top: 20px;
  }
  :global(main.inside) .said {
    scroll-margin-top: 76px; /* below what stays on top there */
  }
  .judge .b {
    justify-content: center;
    height: auto;
    min-height: var(--h-l);
    max-width: 100%;
  }
  .judge .lk {
    min-height: 44px;
    padding: 0 6px;
  }
  .put {
    display: grid;
    gap: 10px;
  }
  .new {
    position: fixed;
    z-index: 3;
    bottom: max(20px, env(safe-area-inset-bottom));
    left: 50%;
    translate: -50% 0;
    white-space: nowrap;
    box-shadow: 0 12px 32px -12px rgb(0 0 0 / 0.5);
  }
  .new :global(svg) {
    rotate: 90deg;
  }
  .by {
    margin-bottom: 6px;
    color: var(--mute);
  }
  .bub {
    padding: 16px 20px;
    border-radius: 6px 22px 22px 22px;
    background: var(--surface);
    box-shadow: 0 0 0 1px var(--hl);
    font-size: var(--t-lead);
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .bub a:not(.file) {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .mine {
    justify-self: end;
    max-width: 88%;
  }
  .mine .by {
    text-align: right;
  }
  .mine .bub {
    border-radius: 22px 6px 22px 22px;
    background: var(--ink);
    color: var(--bg-page);
  }
  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 12px;
  }
  .files img {
    display: block;
    max-width: min(260px, 100%);
    max-height: 220px;
    border-radius: 12px;
  }
  .file {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .moved {
    display: flex;
    align-items: center;
    gap: 10px;
    overflow-wrap: anywhere;
  }
  .think {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .think p {
    max-width: 46ch;
    line-height: 1.45;
  }
  .on {
    display: grid;
    gap: 10px;
    margin-top: var(--s4);
  }
  .more {
    display: flex;
    align-items: flex-end;
    gap: 8px;
  }
  .more .in {
    flex: 1;
    min-width: 0;
    min-height: 44px;
    max-height: 40vh;
    padding-block: 10px;
    line-height: 1.375;
    resize: none;
    field-sizing: content;
  }
  .more > .b {
    flex: none;
    height: 44px;
  }
  .lost .more {
    margin-top: 8px;
  }
  .foot {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 4px 16px;
  }
  @media (max-width: 560px) {
    .judge .b {
      flex: 1 1 auto;
      padding-inline: 14px;
    }
    .on .more {
      flex-wrap: wrap;
      justify-content: space-between;
    }
    .on .why :global(.q) {
      margin-left: auto;
    }
    .on .more .in {
      flex-basis: 100%;
    }
    .lost .more {
      flex-wrap: wrap;
    }
    .lost .more .b {
      width: 100%;
      justify-content: center;
    }
  }
</style>

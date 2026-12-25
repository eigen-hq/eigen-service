<script lang="ts">
  // How a question went on: what was said, who is next, and a way to write
  // on. It looks again by itself: often while the answer is written, seldom later.
  import type { Fault as Wrong } from "@cell/app/api";
  import Fault from "@cell/app/Fault.svelte";
  import { about, day, daysTo, num, onDay, t, time } from "./words.ts";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick, untrack } from "svelte";
  import Clip from "./Clip.svelte";
  import DoubtOf from "./Doubt.svelte";
  import { Files } from "./files.svelte.ts";
  import { draft, own } from "./keep.ts";
  import { answers, arrived, asFault, closed, get, once, patient, ring, say, typed, waits, whenBack, type Asked, type Doubt, type House, type Turn } from "./net.ts";
  import Say from "./Say.svelte";
  import Without from "./Without.svelte";

  let { token, anew, house, led = false, open = true, company = $bindable(""), headline = $bindable("") }: { token: string; anew: () => void; house?: House; /** One came here from another view of this page. */ led?: boolean; /** Someone can see it: the corner of a website may be shut. */ open?: boolean; company?: string; headline?: string } = $props();
  type Want = { happy?: number; person?: boolean; email?: string; sure?: boolean };
  const had = draft.get(untrack(() => token));
  let asked = $state.raw<Asked>(), fault = $state.raw<Wrong>(), busy = $state(false);
  let more = $state(had.text ?? ""), other = $state(""), form = $state<"" | "why" | "address" | "call">(""), moved = $state(false);
  let head1 = $state<HTMLElement>(), list = $state<HTMLElement>(), field = $state<HTMLTextAreaElement>(), place = $state<HTMLInputElement>();
  let want = $state.raw<Want>(), without = $state(false); // what was pressed and has not arrived; and that a file would stay behind
  const files = new Files(had.files), MOST = 20000; // as the server takes it
  $effect(() => draft.put(token, { text: more, files: files.list.filter((x) => x.key).map(({ name, key }) => ({ name, key })) }));

  // The top of what was said last comes to where one looks, unless it stands there already.
  let fresh = $state(false), still = true; // still: they are where the page put them
  const newest = () => list?.querySelector<HTMLElement>(":scope > .said:last-of-type, :scope > .said:has(+ .after)");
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

  const ours = $derived(house?.phone ?? "");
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
      if (asFault(e).status === 404) return own.drop(token);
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
    const l = own.of(token), others = own.all().some((x) => x.token !== token && x.waits), n = answers(asked), to = waits(asked), sees = open && !document.hidden;
    if (l && sees) own.put(token, n, to);
    if (l || !others) say({ ask: "state", waits: (!!l && to) || others, news: !!l && !sees && n > l.seen }); // of one asked elsewhere this device keeps nothing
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
      if (w.email) ((typed[token] = w.email), (other = ""));
      moved = !!w.email && !said; // else the number stands in their own words now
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
    (x === "address" || x === "call" ? place : field)?.focus();
  }

  const last = $derived(asked?.turns.at(-1)), wait4 = $derived(!!asked && waits(asked));
  /** A person of ours wrote last: nobody judges that, one writes back. */
  const person = $derived(!!last && !last.mine && !last.ai);
  // Whoever wrote a mail comes here from its last line: did it help, or rather a person?
  /** Our mail waits for a word from them, or nothing goes on. */
  const reply = $derived(!!asked?.reply && asked.turns.some((x) => x.mailed));
  const judge = $derived(!!asked && !asked.shut && !reply && asked.state === "answered" && !asked.happy && (asked.byMail ? !last?.mine : !!last?.ai));
  /** They say what was missing. */
  const why = $derived(form === "why" && judge);
  /** A letter: first that it is here and what happens now, then its first lines. */
  const long = (x: Turn) => x.mine && (x.text.length > 600 || x.text.split("\n").length > 12);
  /** Only their question stands here yet: what happens now stands above it. */
  const early = $derived(wait4 && asked!.turns.length === 1);
  let read = $state<Record<number, boolean>>({}), broken = $state<Record<number, boolean>>({}); // letters they opened; pictures this browser cannot show
  const head = $derived(
    !asked ? ""
      : asked.shut ? (wait4 ? t("Die Antwort kommt per Mail.", "The answer comes by mail.") : t("Unsere Antwort ist in der Mail.", "Our answer is in the mail."))
      : wait4 && asked.who ? t(`${asked.who} kümmert sich darum.`, `${asked.who} is taking care of it.`)
      : early && long(last!) ? t("Danke, der Brief ist da.", "Thank you, your letter is here.")
      : asked.state === "working" ? (asked.late ? t("Das dauert heute länger.", "This takes longer today.") : t("Moment, ich lese nach.", "One moment, looking it up."))
      : asked.state === "people" ? (person && last!.by ? t(`${last!.by} ist dran.`, `${last!.by} is on it.`) : asked.phone ? t("Ein Mensch ruft an.", "A person will call.") : t("Das beantwortet ein Mensch.", "A person answers this."))
      : asked.happy > 0 ? t("Schön, dass es geholfen hat.", "Good to hear it helped.")
      : last?.mailed ? (reply ? t("Bitte einmal auf unsere Mail antworten.", "Please reply to our mail once.") : t("Unsere Antwort ist in der Mail.", "Our answer is in the mail."))
      : last?.call ? t("Wir haben telefoniert.", "We talked on the phone.")
      : person ? (last!.by ? t(`${last!.by} hat geschrieben.`, `${last!.by} has written.`) : t("Wir haben geschrieben.", "We have written."))
      : asked.byMail && judge ? t("Hat unsere Antwort geholfen?", "Did our answer help?")
      : last && !last.mine ? t("Hier ist die Antwort.", "Here is the answer.")
      : asked.state === "done" ? t("Die Anfrage ist abgeschlossen.", "This request is closed.") : t("Danke, das ist angekommen.", "Thank you, it arrived."),
  );
  $effect(() => void (headline = head));
  /** What they typed here a moment ago stands in full, so they see whether it is right; else a part of it. */
  const full = (part = "") => (part && typed[token]?.replace(part.includes("@") ? "" : /\D/g, "").toLowerCase().endsWith(part.replace(/^.*…\s*/, "")) ? typed[token]! : part.replace("…@", "…\u2060@")); // it does not break there
  const mail = $derived(full(asked?.mail)), phone = $derived(full(asked?.phone).replace(/ /g, "\u00a0"));
  /** Where it will be, and by when. */
  const where = $derived.by(() => {
    const a = asked;
    if (!a) return "";
    const tried = a.missed ? `${onDay(a.missed)} ${t("um", "at")} ${time(a.missed)}` : "", mostly = a.usually && !a.late ? a.usually : "";
    const again = a.again ? [daysTo(a.again) ? onDay(a.again) : "", t(`ab etwa ${about(a.again)} Uhr`, `from about ${about(a.again)} on`)].filter(Boolean).join(" ") : "";
    if (reply) return t(`Unsere Mail ging an ${mail}. Bitte einmal kurz darauf antworten, dann geht es weiter.`, `Our mail went to ${mail}. Please reply to it once, then it goes on.`);
    if (last?.call) return t("Was abgemacht ist, steht gleich auch hier.", "What we agreed will be here in a moment, too.");
    const l = [tried ? "" : closed({ ...a, usually: mostly })];
    if (a.phone) l.push(
      !tried ? (mostly ? t(`Wir rufen unter ${phone} an, meist ${mostly}.`, `We will call ${phone}, usually ${mostly}.`) : t(`Wir rufen unter ${phone} an.`, `We will call ${phone}.`))
        : again ? t(`Wir haben es ${tried} versucht und probieren es ${again} noch einmal, unter ${phone}.`, `We tried ${tried} and will try ${phone} once more, ${again}.`)
        : t(`Wir haben es ${tried} versucht und probieren es noch einmal, unter ${phone}.`, `We tried ${tried} and will try ${phone} once more.`),
    );
    else l.push(
      !tried ? "" : again ? t(`Wir haben ${tried} angerufen und probieren es ${again} noch einmal.`, `We called ${tried} and will try once more, ${again}.`) : t(`Wir haben ${tried} angerufen und niemanden erreicht.`, `We called ${tried} and reached nobody.`),
      a.byMail ? t(`Die Antwort kommt per Mail an ${mail}.`, `The answer comes by mail to ${mail}.`) : a.mail ? t(`Die Antwort erscheint hier und geht an ${mail}.`, `The answer appears here and goes to ${mail}.`) : t("Die Antwort erscheint hier.", "The answer appears here."),
      mostly && t(`Meist kommt sie ${mostly}.`, `It usually comes ${mostly}.`),
    );
    if (a.late) l.push(t("Es dauert länger als sonst, die Frage liegt weiter bei uns.", "It takes longer than usual, the question is still with us."));
    return l.filter(Boolean).join(" ");
  });
  const now = $derived(asked?.state !== "working" ? (early && !asked?.who && long(last!) ? t("Ein Mensch liest ihn.", "A person reads it.") + " " : "") + where : asked.late ? t(`Die Frage ist angekommen. Die Antwort geht an ${mail}, die Seite kann also zu.`, `The question arrived. The answer goes to ${mail}, so the page can be closed.`) : t("Das dauert meist unter einer Minute. Die Antwort kommt auch per Mail, die Seite kann also zu.", "It usually takes less than a minute. The answer comes by mail too, so the page can be closed."));
  const cap = (x: string) => x.charAt(0).toUpperCase() + x.slice(1);
  const by = (x: Asked["turns"][number]) => (x.mine ? "" : x.call ? (x.by ? t(`${x.by} am Telefon`, `${x.by} on the phone`) : t("Am Telefon", "On the phone")) : x.ai ? t("Beantwortet von unserer KI", "Answered by our AI") : x.by && company ? t(`${x.by} von ${company}`, `${x.by} from ${company}`) : x.by || company || t("Von uns", "From us"));
</script>

<svelte:window onscroll={() => fresh && seen() && (fresh = false)} onpointerdown={() => (still = false)} onwheel={() => (still = false)} onkeydown={() => (still = false)} />
{#snippet address()}
  {@const says = asked!.lost ? t("Richtige Mailadresse", "The right mail address") : form === "call" ? t("Telefonnummer", "Phone number") : t("Mailadresse oder Telefonnummer", "Mail address or phone number")}
  <form novalidate onsubmit={(e) => (e.preventDefault(), move(other))}>
    <div class="more"><input class="in" type={form === "call" ? "tel" : "email"} inputmode={form === "address" ? "text" : undefined} autocomplete={form === "call" ? "tel" : "email"} bind:this={place} bind:value={other} placeholder={says} aria-label={says} />{#if !asked!.lost}<button type="button" class="b l q" onclick={() => ((doubt = fault = undefined), show(""))}>{t("Zurück", "Back")}</button>{/if}<button class="b p l" disabled={!other.trim() || busy}>{asked!.lost ? t("Dorthin senden", "Send it there") : form === "call" ? t("Bitte anrufen", "Please call") : t("Ändern", "Change")}</button></div>
  </form>
{/snippet}
{#snippet next()}
  <div class="think">
    {#if !asked!.grave}<Mascot mood={asked!.state === "working" ? "think" : "listen"} size={44} />{/if}
    <div>
      {#if asked!.grave}<p class="b1">{t("Das tut uns leid.", "We are sorry to hear that.")}{#if asked!.grave === "unsafe"}{" "}{t("Was nicht sicher ist, bitte erst einmal nicht weiter benutzen.", "If something is not safe, please stop using it for now.")}{#if asked!.sos}{" "}{t("Bei Feuer, Rauch oder Verletzten gilt der Notruf", "In case of fire, smoke or someone hurt, call")} <a href="tel:{asked!.sos}">{asked!.sos}</a>.{/if}{/if}</p>{/if}
      {#if !stuck}<p class="t2" role={early ? "status" : undefined}>{now}</p>{/if}
      <div class="ways small">
        {#if asked!.state === "working"}<button type="button" class="b l" disabled={busy} onclick={() => tell({ person: true })}><Icon name="user" size={16} />{t("Lieber ein Mensch", "Talk to a person instead")}</button>{/if}
        {#if asked!.mail}<button type="button" class="lk" onclick={() => show("call")}>{t("Lieber ein Anruf", "Get a call instead")}</button>{/if}
        {#if asked!.unsent}<button type="button" class="lk" onclick={() => show("address")}>{asked!.phone ? t("Nummer ändern", "Change the number") : t("Adresse ändern", "Change the address")}</button>{/if}
        {#if ours}<a class="lk" href="tel:{ours.replace(/[^\d+]/g, "")}">{ring(house ?? {})}: {ours.replace(/ /g, "\u00a0")}</a>{/if}
      </div>
    </div>
  </div>
  {#if form === "address" || form === "call"}
    <div class="put">
      <p class="b1">{form === "call" ? t("Welche Nummer sollen wir anrufen?", "Which number should we call?") : t("Wohin soll die Antwort?", "Where should the answer go?")}</p>
      {@render address()}
      {@render asks()}
    </div>
  {/if}
{/snippet}
{#snippet asks()}
  {#if doubt && doubt.at === other.trim()}<DoubtOf {doubt} email={doubt.at} {busy} swap={(a) => ((other = a), move(a))} keep={() => move(other, true)} edit={() => ((doubt = undefined), place?.focus(), place?.select())} />{/if}
{/snippet}

{#if fault && !asked}<section class="card" data-seen><Fault {fault}><button class="b p" onclick={anew}>{t("Neue Frage stellen", "Ask a new question")}</button></Fault></section>
{:else if asked}
  <h1 tabindex="-1" bind:this={head1}>{head}</h1>
  {#if asked.byMail && !asked.turns.length && judge}<p class="t2 lead">{t("Sie steht in unserer Mail. Hier zeigen wir sie nicht, damit sie niemand sonst liest.", "It is in our mail. We do not show it here, so nobody else reads it.")}</p>{/if}
  {#if last?.mailed && !wait4 && !asked.shut}<p class="t2 lead">{reply ? where : t(`Sie ging an ${mail}. Hier zeigen wir sie nicht, damit sie niemand sonst liest.`, `It went to ${mail}. We do not show it here, so nobody else reads it.`)}</p>{/if}
  {#if asked.shut}<p class="t2 lead">{t(`Sie geht an ${mail}. Hier zeigen wir sie nicht, damit sie niemand sonst liest. Fehlt noch etwas, genügt eine Antwort auf die Mail.`, `It goes to ${mail}. We do not show it here, so nobody else reads it. If something is missing, a reply to the mail is enough.`)}</p>{/if}
  {#if asked.state === "done" && last?.mine && !asked.shut && asked.happy <= 0}<p class="t2 lead">{t("Fehlt noch etwas? Hier ist Platz dafür, dann geht es weiter.", "Is something missing? Write it here, and it goes on.")}</p>{/if}
  {#if early && !asked.shut}{@render next()}{/if}
  <ol aria-live="polite" bind:this={list} onloadcapture={() => still && !led && last && !last.mine && bring()}>
    {#each asked.turns as x, i (i)}
      <li class="said" class:mine={x.mine}>
        <p class="by small">{cap([by(x), day(x.at), time(x.at)].filter(Boolean).join(", "))}</p>
        {#if x.mailed}<p class="t2 sent"><Icon name="mail" size={16} />{t("Das steht in unserer Mail.", "This is in our mail.")}</p>
        {:else if x.text || x.files?.length}
          <div class="bub">
            <p class:fold={long(x) && !read[i]}>{#if x.mine}{x.text}{:else}<Say text={x.text} />{/if}</p>
            {#if long(x)}<button type="button" class="lk small" aria-expanded={!!read[i]} onclick={() => (read[i] = !read[i])}>{read[i] ? t("Weniger", "Less") : t("Ganz lesen", "Read all of it")}</button>{/if}
            {#if x.files?.length}<ul class="files">{#each x.files as f (f.id)}{@const at = `/ask/api/at/${token}/file/${f.id}`}<li>{#if f.mime.startsWith("image/") && !broken[f.id]}<a href={at} target="_blank" rel="noreferrer"><img src={at} alt={f.name} loading="lazy" onerror={() => (broken[f.id] = true)} /></a>{:else}<a class="file" href={at} target="_blank" rel="noreferrer"><Icon name="clip" size={14} />{f.name}</a>{/if}</li>{/each}</ul>{/if}
          </div>
        {/if}
      </li>
    {/each}
    {#if wait4 && !early && !asked.shut}<li class="after">{@render next()}</li>{/if}
  </ol>
  {#if judge && !why}
    <div class="acts judge">
      <button class={["b l", !asked.lost && "p"]} disabled={busy} onclick={() => tell({ happy: 1 })}><Icon name="check" size={14} />{t("Das hat geholfen", "That helped")}</button>
      <button class="b l" disabled={busy} onclick={() => show("why")}>{t("Das hat nicht geholfen", "That did not help")}</button>
      <button class="lk small" disabled={busy} onclick={() => tell({ person: true })}>{t("Lieber ein Mensch", "Talk to a person instead")}</button>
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
  {:else if moved && !fault}
    <p class="moved" role="status"><Icon name="check" size={16} />{asked.phone ? t(`Danke, wir nehmen diese Nummer: ${phone}.`, `Thank you, we will use this number: ${phone}.`) : t(`Danke, die Antwort geht an ${mail}.`, `Thank you, the answer goes to ${mail}.`)}</p>
  {/if}
  {#if fault}<Fault {fault} small />{/if}
  {#if !asked.shut}<form class="on" onsubmit={(e) => (e.preventDefault(), send())}>
    {#if why}<p><b class="b1">{t("Was fehlt noch?", "What is still missing?")}</b> <span class="t2">{t("Ein Mensch liest es und antwortet.", "A person reads it and answers.")}</span></p>{/if}
    <Clip {files} list />
    {#if without && files.bad.length}<Without {files} go={() => ((without = false), void tell(want ?? {}))} />{/if}
    {#if more.length > MOST}<p class="small long" role="status">{t(`Das sind ${num(more.length)} Zeichen, ${num(MOST)} gehen auf einmal. Der Rest passt als Datei dazu.`, `That is ${num(more.length)} characters, ${num(MOST)} work at once. The rest fits in as a file.`)}</p>{/if}
    <div class="more" class:why><textarea class="in" rows={why ? 3 : 1} bind:this={field} bind:value={more} onpaste={files.paste} onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && (e.preventDefault(), send())} placeholder={why ? t("Zum Beispiel: Es ging um das andere Rad.", "For example: it was about the other bike.") : person ? t("Zurückschreiben", "Reply") : t("Noch etwas dazu", "Add something")} aria-label={why ? t("Was fehlt noch?", "What is still missing?") : t("Noch etwas dazu schreiben", "Add something")}></textarea><Clip {files} />{#if why}<button type="button" class="b l q" onclick={() => show("")}>{t("Zurück", "Back")}</button>{/if}<button class={["b l", why && "p"]} disabled={(!why && !more.trim() && !files.list.length) || more.length > MOST || busy}>{busy && files.busy ? t(`Lädt hoch, ${files.part} %`, `Uploading, ${files.part} %`) : why ? t("An einen Menschen", "To a person") : t("Senden", "Send")}</button></div>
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
    grid-template-columns: minmax(0, 1fr);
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
    overflow-wrap: anywhere;
  }
  .bub > p {
    white-space: pre-wrap;
  }
  .bub > .fold {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 5;
    line-clamp: 5;
    overflow: hidden;
  }
  .bub .lk {
    min-height: 32px;
    color: inherit;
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
  .sent {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .think {
    display: flex;
    flex-wrap: wrap; /* with large letters the face stands above */
    align-items: flex-start;
    gap: 14px;
  }
  .think > div {
    display: grid;
    flex: 1 1 14rem;
    gap: 6px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .think p {
    max-width: 52ch;
    line-height: 1.45;
  }
  .think p a {
    text-decoration: underline;
    text-underline-offset: 3px;
    white-space: nowrap;
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 20px;
  }
  .ways > :global(*) {
    min-height: 2.5rem;
  }
  .ways .b {
    text-align: left;
  }
  .ways a {
    display: inline-flex;
    align-items: center;
  }
  .on {
    display: grid;
    gap: 10px;
    margin-top: var(--s4);
  }
  .more {
    display: flex;
    flex-wrap: wrap; /* the field takes a line of its own where there is little room, or the letters are large */
    align-items: flex-end;
    justify-content: space-between;
    gap: 8px;
  }
  .more .in {
    flex: 1 1 15rem;
    min-width: 0;
    min-height: var(--h-l);
    max-height: 40vh;
    padding-block: calc((var(--h-l) - 1.5em) / 2);
    background: var(--bg-page);
    line-height: 1.5;
    resize: none;
    field-sizing: content;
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
    .more .in {
      flex-basis: 100%;
    }
    .more > .q {
      margin-left: auto;
    }
    .lost .more .b {
      width: 100%;
      justify-content: center;
    }
  }
</style>

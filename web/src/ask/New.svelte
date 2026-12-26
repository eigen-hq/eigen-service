<script lang="ts">
  // One field for the question and where the answer goes: what fits is there while one types, an address in it is
  // read, and only where there is none a field for it appears below. The question leaves with one press.
  import type { Fault as Wrong } from "@cell/app/api";
  import Fault from "@cell/app/Fault.svelte";
  import { num, t } from "./words.ts";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick, untrack } from "svelte";
  import Answers from "./Answers.svelte";
  import Clip from "./Clip.svelte";
  import DoubtOf from "./Doubt.svelte";
  import { Files } from "./files.svelte.ts";
  import { draft, own, type Own, type Way } from "./keep.ts";
  import { answers, asFault, closed, get, inside, once, patient, ring, say, typed, waits as toCome, whenBack, type Asked, type Doubt, type House, type Shown } from "./net.ts";
  import Notices from "./Notices.svelte";
  import Without from "./Without.svelte";

  let { house, asked, mine, before = "", open = true, headline = $bindable(""), back }: { house: House; asked: (token: string) => void; /** What was asked on this device. */ mine: Own[]; /** The question they come from, which may be none of these. */ before?: string; /** Someone can see it: the corner of a website may be shut. */ open?: boolean; headline?: string; back: (token: string) => void } = $props();
  // What stood here before a reload, or before they went to look at another page.
  const had = draft.get("new");
  let text = $state(had.text ?? ""), name = $state(had.name ?? ""), email = $state(had.email ?? ""), way = $state<Way>(had.way ?? ""), trap = $state(""), busy = $state(false), over = $state(false);
  let fault = $state.raw<Wrong>(), found = $state.raw<Shown[]>([]), glad = $state(false), pressed = $state(false), change = $state(false);
  let was = ""; // what stood there when an answer was enough
  let mailField = $state<HTMLInputElement>(), area = $state<HTMLTextAreaElement>();
  const files = new Files(had.files), MOST = 20000; // as the server takes it
  $effect(() => draft.put("new", { text, name, email, way, files: files.list.filter((x) => x.key).map(({ name, key }) => ({ name, key })) }));

  // What fits comes a moment after one stops typing, and it stays while the next search runs.
  $effect(() => {
    const q = (heard ? text.replace(read, " ") : text).trim();
    if (q.length < 6) {
      found = [];
      return;
    }
    let on = true;
    const w = setTimeout(async () => {
      const r = await get<{ answers: Shown[] }>("find", { text: q.slice(0, 500) }).catch(() => undefined);
      if (on && r) found = r.answers;
    }, 320);
    return () => ((on = false), clearTimeout(w));
  });
  function enough(x: Shown) {
    void get("helped", { topic: x.topic }).catch(() => {});
    was = text;
    glad = true;
    text = "";
    files.clear();
    if (!inside) history.pushState({ glad: true }, ""); // the button for back leads to the answer, not away from here
  }
  function ungladden() {
    glad = false;
    text ||= was;
    void tick().then(() => area?.focus());
  }
  $effect(() => {
    if (inside && open && matchMedia("(hover: hover)").matches) area?.focus({ preventScroll: true });
  });
  const hello = $derived(house.hello || t("Wie können wir helfen?", "How can we help?")), thanks = t("Schön, dann ist alles klar.", "Great, all sorted then.");
  $effect(() => void (headline = glad ? thanks : hello));

  // What was asked before: the way back stays, also when it was settled meanwhile. The one with news stands first.
  type Prior = { token: string; text: string; there: boolean; asked: Asked };
  let priors = $state.raw<Prior[]>([]), all = $state(false);
  $effect(() => {
    const l = mine.some((x) => x.token === before) || !before ? mine : [{ token: before, at: 0, seen: 99 }, ...mine];
    const look = async (x: Own): Promise<Prior | undefined> => {
      try {
        const a = await get<Asked>("at/" + x.token);
        return { token: x.token, text: a.turns.find((y) => y.mine)?.text ?? "", there: answers(a) > x.seen, asked: a };
      } catch (e) {
        if (asFault(e).status === 404) own.drop(x.token);
      }
    };
    void Promise.all(l.slice(0, 5).map(look)).then((got) => {
      priors = got.filter((x) => !!x).sort((a, b) => Number(b.there) - Number(a.there));
      say({ ask: "state", waits: priors.some((x) => toCome(x.asked)), news: !open && priors.some((x) => x.there) });
    });
  });
  const how = (x: Prior) => (x.there ? t("Die Antwort ist da", "The answer is here") : toCome(x.asked) ? t("Wartet auf die Antwort", "Waiting for the answer") : answers(x.asked) ? t("Beantwortet", "Answered") : t("Abgeschlossen", "Closed"));
  /** Where an earlier answer went, this one can go, too: they see where, and change it. */
  const like = $derived(change || email ? undefined : priors.find((x) => !x.asked.lost && !x.asked.byMail && (way === "call" ? x.asked.phone : x.asked.mail || (way && x.asked.phone))));

  $effect(() => {
    say({ ask: "deep", on: glad });
    return () => say({ ask: "deep", on: false });
  });
  const went = () => void (!inside && glad && !history.state?.glad && ungladden());
  const told = (e: MessageEvent) => inside && glad && e.source === parent && e.data?.ask === "back" && ungladden();

  // Who writes the address into the question need not write it once more. Their own stands last: before it may be whom
  // they wrote to so far. Ours is none.
  let read = $state("");
  const there = $derived(way === "call" ? /(?:\+|\b0)[\d (/).-]{6,20}\d/g : /[^\s@<>()[\],;:"]+@[^\s@<>()[\],;:"]+\.\p{L}{2,}/gu);
  const named = $derived([...new Set(text.match(there) ?? [])].filter((x) => x.toLowerCase() !== house.mail?.toLowerCase()));
  $effect(() => {
    const at = named.at(-1) ?? "";
    untrack(() => {
      if (at !== read && email === read) email = at;
      read = at;
    });
  });
  const to = $derived(email.trim());
  const isMail = $derived(/^[^\s@]+@[^\s@]+$/.test(to)), isTel = $derived(/^\+?[\d (/).-]{5,24}$/.test(to));
  /** They said it in the question: it is shown, and not asked for. With two of them they see which one it is. */
  const heard = $derived(!change && !!to && to === read && named.length === 1 && (isMail || isTel));
  /** What they ask, without where the answer goes. */
  const asks = $derived((heard ? text.replace(read, "") : text).replace(/[\s.,;:!-]+/g, ""));
  /** Where the answer goes is asked beside the question, once there is one; not at all where it is known. */
  const wants = $derived(!like && !heard && !!(text.trim() || files.list.length || email || name || way || change));
  /** They want to write it into its field. */
  const alter = (all = false) => ((change = true), void tick().then(() => (mailField?.focus(), all && mailField?.select())));

  const go = (x: Way) => ((way = x), void tick().then(() => (text.trim() ? (mailField ?? area) : area)?.focus()));

  /** What is still missing once they pressed the button: said in words, instead of a button that does nothing. */
  const lack = $derived(!pressed ? "" : !asks ? "text" : like ? "" : !to ? "to" : isMail || (way && isTel) ? "" : isTel ? "tel" : "odd");
  let doubt = $state.raw<Doubt & { at: string }>();
  let sureOf = ""; // the address they said is right
  let without = $state(false); // a file would stay behind: that is asked, not done silently
  async function ask() {
    if (busy) return;
    pressed = true;
    if (lack || text.length > MOST) return void (lack === "text" ? area : mailField)?.focus();
    if (doubt?.at === email) return;
    busy = true;
    if (fault?.code !== "away") fault = undefined;
    try {
      // What leaves is what stands here at that moment, with every file that was still on its way.
      await files.settled();
      if ((without = files.bad.length > 0)) return void (fault = undefined);
      const from = like?.token;
      const r = await get<{ token?: string } & Doubt>("new", once({ text, name, email, trap, sure: sureOf === email, person: !!way, like: from, files: files.keys }, JSON.stringify([text, name, email, way, from]))).catch(patient);
      fault = undefined;
      if (!r.token) return void (doubt = { at: email, ...r });
      typed[r.token] = to;
      draft.put("new", {});
      asked(r.token);
    } catch (x) {
      fault = asFault(x);
      trap = "";
      if (fault.code === "file-gone") files.clear();
      if (fault.code === "short-number") alter(true);
      else if (like && fault.status === 400) change = true; // that address works no more: they type one
    } finally {
      busy = false;
    }
  }
  /** Who comes to it, and by when: said before it is sent, so nobody waits by the phone on a day nobody is there. */
  const person = $derived.by(() => {
    const calls = way === "call" || (way && isTel), by = house.usually ?? "";
    return [closed(house), calls ? (by ? t(`Ein Mensch ruft an, meist ${by}.`, `A person calls, usually ${by}.`) : t("Ein Mensch ruft an.", "A person calls.")) : by ? t(`Das beantwortet ein Mensch, meist ${by}.`, `A person answers this, usually ${by}.`) : t("Das beantwortet ein Mensch.", "A person answers this.")].filter(Boolean).join(" ");
  });
  // The way was cut: what they sent goes off by itself, the moment it is there again.
  const waits = $derived(fault?.code === "away" || (without && !files.stays));
  $effect(() => (waits ? whenBack((sure) => (sure && ((fault = undefined), (without = false)), void ask())) : undefined));
  const today = $derived(house.notices?.filter((x) => x.today) ?? []), later = $derived(house.notices?.filter((x) => !x.today) ?? []);
</script>

<svelte:window onpopstate={went} onmessage={told} />
{#if glad}
  <section class="glad" role="status">
    <Mascot mood="happy" size={64} />
    <h1>{thanks}</h1>
    <button class="b l" onclick={() => ((was = ""), ungladden())}>{t("Noch etwas fragen", "Ask something else")}</button>
  </section>
{:else}
  {#if priors.length}
    <div class="prior">
      {#each all ? priors : priors.slice(0, 1) as x (x.token)}
        <button onclick={() => back(x.token)}><Icon name={x.there ? "chat" : "back"} size={16} /><span><b>{all ? how(x) : x.there ? t("Zur letzten Frage: Die Antwort ist da", "Back to your last question: the answer is here") : t("Zur letzten Frage", "Back to your last question")}</b>{#if x.text}<small class="cut">{x.text}</small>{/if}</span></button>
      {/each}
      {#if priors.length > 1}<button type="button" class="lk small" aria-expanded={all} onclick={() => (all = !all)}>{all ? t("Weniger zeigen", "Show less") : priors.length === 2 ? t("Eine weitere Frage", "One more question") : t(`${priors.length - 1} weitere Fragen`, `${priors.length - 1} more questions`)}</button>{/if}
    </div>
  {/if}
  {#if today.length}<Notices list={today} line />{/if}
  <h1 tabindex="-1" lang={house.hello ? house.lang : undefined}>{hello}</h1>
  <form
    class={["ask", over && "over"]}
    novalidate
    onsubmit={(e) => (e.preventDefault(), void ask())}
    ondragover={(e) => (e.preventDefault(), (over = true))}
    ondragleave={() => (over = false)}
    ondrop={(e) => (e.preventDefault(), (over = false), files.add(e.dataTransfer?.files))}
  >
    <textarea bind:this={area} bind:value={text} rows="3" required aria-invalid={lack === "text"} aria-describedby={lack === "text" ? "lack" : undefined} onpaste={files.paste} aria-label={t("Die Frage", "The question")} placeholder={like ? t("Worum geht es? Eine Bestellnummer hilft, wenn es eine gibt.", "What is it about? An order number helps, if there is one.") : way === "call" ? t("Worum geht es, und welche Nummer sollen wir anrufen?", "What is it about, and which number should we call?") : way ? t("Worum geht es, und wohin geht die Antwort? Eine Mailadresse oder eine Telefonnummer genügt.", "What is it about, and where should the answer go? A mail address or a phone number is enough.") : t("Worum geht es, und an welche Mailadresse geht die Antwort? Eine Bestellnummer hilft, wenn es eine gibt.", "What is it about, and which mail address should the answer go to? An order number helps, if there is one.")}></textarea>
    {#if lack === "text"}<p class="lack pad" id="lack" role="alert">{files.list.length ? t("Ein Satz dazu fehlt noch: Worum geht es?", "One sentence is still missing: what is it about?") : t("Worum geht es? Ein Satz genügt.", "What is it about? One sentence is enough.")}</p>{/if}
    {#if files.list.length || files.over}<div class="pad"><Clip {files} list /></div>{/if}
    {#if wants}
      <div class="two">
        <div>
          <label><span>{way === "call" ? t("Telefonnummer", "Phone number") : way ? t("E-Mail oder Telefonnummer", "Email or phone number") : t("E-Mail für die Antwort", "Email for the answer")}</span><input type={way === "call" ? "tel" : "email"} required aria-invalid={!!lack && lack !== "text"} aria-describedby={lack && lack !== "text" ? "lack" : undefined} inputmode={way === "person" ? "text" : undefined} autocomplete={way === "call" ? "tel" : "email"} bind:value={email} bind:this={mailField} /></label>
          {#if lack && lack !== "text"}
            <p class="lack" id="lack" role="alert">
              {#if lack === "tel"}<button type="button" class="b p l" onclick={() => ((way = "call"), void ask())}><Icon name="phone" size={16} />{t("Sollen wir unter dieser Nummer anrufen?", "Shall we call this number?")}</button>
              {:else if way === "call"}{lack === "to" ? t("Welche Nummer sollen wir anrufen?", "Which number should we call?") : t("Da fehlt noch etwas. Eine Nummer sieht aus wie 0341 12345.", "Something is still missing. A number looks like 0341 12345.")}
              {:else if lack === "to"}{way ? t("Wohin soll die Antwort? Eine Mailadresse oder eine Telefonnummer fehlt noch.", "Where should the answer go? A mail address or a phone number is still missing.") : t("Wohin soll die Antwort? Die Mailadresse fehlt noch.", "Where should the answer go? The mail address is still missing.")}
              {:else}{t("Da fehlt noch etwas. Eine Mailadresse sieht aus wie lena@beispiel.de.", "Something is still missing. A mail address looks like lena@example.com.")}{/if}
            </p>
          {/if}
        </div>
        <div><label><span>{t("Name (freiwillig)", "Name (optional)")}</span><input autocomplete="name" bind:value={name} /></label></div>
      </div>
    {:else if text.trim()}{@const tel = like ? like.asked.phone : isTel ? to : ""}
      <p class="small pad" aria-live="polite">{tel ? t(`Wir rufen an: ${tel}.`, `We will call: ${tel}.`) : t(`Die Antwort kommt an ${like ? like.asked.mail : to}.`, `The answer comes to ${like ? like.asked.mail : to}.`)} <button type="button" class="lk" onclick={() => alter()}>{t("Ändern", "Change")}</button></p>
    {/if}
    <!-- Below the fields: it comes a moment after the last letter, when one is on the way to the next one. -->
    <div aria-live="polite">
      {#if found.length}
        <div class="found">
          <p class="small t2">{t("Vielleicht ist das schon die Antwort:", "Perhaps this is the answer already:")}</p>
          <Answers list={found} speaks={house.speaks} first {enough} />
        </div>
      {/if}
    </div>
    {#if wants || heard}<input class="trap" tabindex="-1" autocomplete="off" aria-hidden="true" bind:value={trap} name="leave-empty" />{/if}
    {#if doubt && doubt.at === email}<DoubtOf {doubt} {email} {busy} swap={(a) => ((email = a), (doubt = undefined), void ask())} keep={() => ((sureOf = email), (doubt = undefined), void ask())} edit={() => ((doubt = undefined), alter(true))} />{/if}
    {#if without && files.bad.length}<Without {files} go={() => ((without = false), void ask())} />{/if}
    {#if text.length > MOST}<p class="small pad long" role="status">{t(`Das sind ${num(text.length)} Zeichen, ${num(MOST)} gehen auf einmal. Der Rest passt als Datei dazu.`, `That is ${num(text.length)} characters, ${num(MOST)} work at once. The rest fits in as a file.`)}</p>{/if}
    {#if fault}<div class="pad"><Fault {fault} small /></div>{/if}
    <div class="foot" hidden={doubt?.at === email}><!-- the doubt has its own ways on -->
      <Clip {files} />
      <p class="small mute">{way ? person : t("Zuerst antwortet unser Computer (KI). Weiß er es nicht, antwortet ein Mensch.", "Our computer (AI) answers first. If it is unsure, a person takes over.")}</p>
      <button class="b p l" disabled={busy}>{busy ? (files.busy ? t(`Lädt hoch, ${files.part} %`, `Uploading, ${files.part} %`) : t("Wird gesendet", "Sending")) : found.length ? t("Trotzdem fragen", "Ask anyway") : t("Abschicken", "Send")}{#if !busy}<Icon name="arrow" size={14} />{/if}</button>
    </div>
  </form>
  <div class="ways small">
    {#if !way}<button type="button" class="lk" onclick={() => go("person")}><Icon name="user" size={16} />{t("Lieber ein Mensch", "Talk to a person instead")}</button>{/if}
    {#if way !== "call"}<button type="button" class="lk" onclick={() => go("call")}><Icon name="phone" size={16} />{t("Lieber ein Anruf", "Get a call instead")}</button>{/if}
    {#if way}<button type="button" class="lk" onclick={() => go("")}><Icon name="ai" size={16} />{t("Lieber sofort eine automatische Antwort", "Get an automatic answer right away")}</button>{/if}
    {#if house.phone}<a class="lk" href="tel:{house.phone.replace(/[^\d+]/g, "")}"><Icon name="phone" size={16} />{ring(house)}: {house.phone.replace(/ /g, "\u00a0")}</a>{/if}
  </div>
  {#if later.length}<Notices list={later} />{/if}
  {#if house.often?.length && !text.trim()}
    <section class="often">
      <h2>{t("Oft gefragt", "Common questions")}</h2>
      <Answers list={house.often} speaks={house.speaks} {enough} />
    </section>
  {/if}
{/if}

<style>
  /* The card is the field: what one writes into stands in rows, with one line around them all. */
  .ask {
    display: grid;
    gap: 12px;
    padding: 8px;
    border-radius: var(--r-card);
    background: var(--bg-page);
    box-shadow: 0 0 0 1px var(--edge), 0 20px 60px -30px color-mix(in oklch, #000 40%, transparent);
    overflow: clip;
  }
  .ask:has(textarea:focus-visible) {
    box-shadow: 0 0 0 2px var(--focus), 0 20px 60px -30px color-mix(in oklch, #000 40%, transparent);
  }
  .ask > :global(div:empty) {
    display: none;
  }
  .prior {
    display: grid;
    justify-items: start;
    gap: 6px;
  }
  .prior button:not(.lk) {
    display: flex;
    align-items: center;
    gap: 12px;
    max-width: 100%;
    min-height: 48px;
    padding: 8px 18px 8px 14px;
    border: 0;
    border-radius: 24px;
    background: var(--field);
    color: var(--ink);
    text-align: left;
    line-height: 1.35;
  }
  .prior button:not(.lk):hover {
    background: var(--tint2);
  }
  .prior .lk {
    min-height: 32px;
    padding: 0 14px;
  }
  .prior span {
    display: grid;
    min-width: 0;
  }
  .prior b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .prior small {
    color: var(--t2);
  }
  h1:focus {
    outline: none;
  }
  .long {
    color: var(--warn-ink, var(--ink));
    line-height: 1.45;
  }
  .over {
    box-shadow: 0 0 0 2px var(--ink);
  }
  textarea {
    width: 100%;
    min-height: 116px;
    max-height: 50vh;
    padding: 14px 8px;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: 1.125rem;
    line-height: 1.5;
    resize: none;
    field-sizing: content;
  }
  textarea:focus-visible {
    outline: 0; /* the card wears it */
  }
  .lack {
    font-weight: 500;
    line-height: 1.45;
  }
  .lack .b {
    height: auto;
    min-height: var(--h-l);
    padding-block: 8px;
    line-height: 1.25;
    text-align: left;
    white-space: normal;
  }
  .pad {
    padding: 0 8px;
  }
  .found {
    padding: 12px 14px 0;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
    margin: 0 -8px;
  }
  .two > div {
    display: grid;
    align-content: start;
    gap: 6px;
    padding: 12px 16px;
    box-shadow: 0 0 0 0.5px var(--edge);
  }
  .two > div:has(input:focus-visible) {
    border-radius: 6px;
    box-shadow: inset 0 0 0 2px var(--focus);
  }
  @media (prefers-reduced-motion: no-preference) {
    .two {
      animation: come var(--d2) var(--ease);
    }
    @keyframes come {
      from {
        opacity: 0;
        translate: 0 -6px;
      }
    }
  }
  .two label > span {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .two input {
    width: 100%;
    min-height: 2.25rem;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font-size: 1.125rem;
  }
  .two input:focus-visible {
    outline: 0; /* its row wears it */
  }
  .trap {
    position: absolute;
    left: -9999px;
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 0 8px 8px;
  }
  .foot[hidden] {
    display: none;
  }
  .foot p {
    flex: 1;
    min-width: 0;
    max-width: 46ch;
    margin-right: auto;
    line-height: 1.4;
  }
  .foot > :global(.b) {
    flex: none;
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    gap: 0 24px;
    margin: -12px 16px -8px;
  }
  .ways > * {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    min-height: 44px;
    text-align: left;
    line-height: 1.35;
  }
  .ways :global(svg) {
    flex: none;
  }
  .often {
    margin-top: var(--s4);
  }
  .often h2 {
    margin-bottom: 4px;
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .glad {
    display: grid;
    justify-items: start;
    gap: var(--s4);
  }
  @media (max-width: 560px) {
    .foot {
      flex-wrap: wrap;
    }
    .foot p {
      flex: 1 1 min(180px, 100%);
    }
    .foot > .b {
      width: 100%;
      justify-content: center;
    }
  }
</style>

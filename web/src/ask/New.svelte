<script lang="ts">
  // One field. While one types, what fits is there already; if it is not
  // enough, the question goes off with a mail address and whatever photo helps.
  import { asFault, type Fault as Wrong } from "@cell/app/api";
  import Fault from "@cell/app/Fault.svelte";
  import { num, t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick } from "svelte";
  import Answers from "./Answers.svelte";
  import Clip from "./Clip.svelte";
  import DoubtOf from "./Doubt.svelte";
  import { Files } from "./files.svelte.ts";
  import { draft, last } from "./keep.ts";
  import { answers, get, inside, once, patient, say, waits as toCome, whenBack, type Asked, type Doubt, type House, type Shown } from "./net.ts";
  import Notices from "./Notices.svelte";
  import Without from "./Without.svelte";

  let { house, asked, before = "", open = true, headline = $bindable(""), back }: { house: House; asked: (token: string) => void; /** An earlier question of theirs to go back to. */ before?: string; /** Someone can see it: the corner of a website may be shut. */ open?: boolean; headline?: string; back: () => void } = $props();
  // What stood here before a reload, or before they went to look at another page.
  const had = draft.get("new"), again = !!had.text && had.step === 2 && (inside || history.state?.step === 2);
  let text = $state(had.text ?? ""), name = $state(had.name ?? ""), email = $state(had.email ?? ""), human = $state(!!had.human), trap = $state(""), step = $state(again ? 2 : 1), busy = $state(false), over = $state(false);
  let fault = $state.raw<Wrong>(), found = $state.raw<Shown[]>([]), glad = $state(false), pressed = $state(false);
  let mailField = $state<HTMLInputElement>(), area = $state<HTMLTextAreaElement>();
  const files = new Files(had.files), MOST = 20000; // as the server takes it
  $effect(() => draft.put("new", { text, name, email, human, step, files: files.list.filter((x) => x.key).map(({ name, key }) => ({ name, key })) }));

  // What fits comes a moment after one stops typing, and it stays while the next search runs.
  $effect(() => {
    const q = text.trim();
    if (q.length < 6) {
      found = [];
      return;
    }
    let on = true;
    const w = setTimeout(async () => {
      const r = await get<{ answers: Shown[] }>("find?q=" + encodeURIComponent(q.slice(0, 500))).catch(() => undefined);
      if (on && r) found = r.answers;
    }, 320);
    return () => ((on = false), clearTimeout(w));
  });
  function enough(x: Shown) {
    void get("helped", { topic: x.topic }).catch(() => {});
    glad = true;
    text = "";
    files.clear();
    if (step === 2) back1();
  }
  $effect(() => {
    if (inside && open && matchMedia("(hover: hover)").matches) area?.focus({ preventScroll: true });
  });
  const hello = $derived(house.hello || t("Wie können wir helfen?", "How can we help?")), thanks = t("Schön, dann ist alles klar.", "Great, all sorted then.");
  $effect(() => void (headline = glad ? thanks : hello));

  // The question before, as long as it still says something.
  let prior = $state.raw<{ text: string; there: boolean }>();
  $effect(() => {
    const l = last.get(), own = !!l && l.token === before;
    if (!l) say({ ask: "state", waits: false, news: false });
    if (!before) return void (prior = undefined);
    void get<Asked>("at/" + before).then(
      (a) => {
        const there = own && answers(a) > l.seen;
        if (own) say({ ask: "state", waits: toCome(a), news: there && !open });
        if ((a.happy > 0 && !toCome(a)) || (a.state === "done" && !there)) return last.drop(before);
        prior = { text: a.turns.find((x) => x.mine)?.text ?? "", there };
      },
      (e) => asFault(e).status === 404 && last.drop(before),
    );
  });

  // The address is a step of its own: a phone's back button leads to the question first, not out of here.
  $effect(() => {
    say({ ask: "deep", on: step === 2 });
    return () => say({ ask: "deep", on: false });
  });
  async function on2() {
    step = 2;
    pressed = false;
    if (!inside) history.pushState({ step: 2 }, "");
    await tick();
    mailField?.focus();
  }
  function back1() {
    if (inside) step = 1;
    else history.back(); // went goes on
  }
  function went() {
    if (inside) return;
    const to = history.state?.step === 2 && text.trim() ? 2 : 1;
    if (to === step) return;
    step = to;
    pressed = false;
    void tick().then(() => (to === 1 ? area : mailField)?.focus());
  }
  const told = (e: MessageEvent) => inside && e.source === parent && e.data?.ask === "back" && ((step = 1), void tick().then(() => area?.focus()));

  const to = $derived(email.trim());
  const isMail = $derived(/^[^\s@]+@[^\s@]+$/.test(to)), isTel = $derived(/^\+?[\d (/).-]{5,24}$/.test(to));
  /** What is still missing once they pressed the button: said in words, instead of a button that does nothing. */
  const lack = $derived(!pressed ? "" : !text.trim() ? "text" : step === 1 ? "" : !to ? "to" : isMail || (human && isTel) ? "" : isTel ? "tel" : "odd");
  let doubt = $state.raw<Doubt & { at: string }>();
  let sureOf = ""; // the address they said is right
  let without = $state(false); // a file would stay behind: that is asked, not done silently
  async function ask() {
    if (busy) return;
    pressed = true;
    if (lack || text.length > MOST) return void (lack === "text" ? area : mailField)?.focus();
    if (step === 1) return void on2();
    if (doubt?.at === email) return;
    busy = true;
    if (fault?.code !== "away") fault = undefined;
    try {
      // What leaves is what stands here at that moment, with every file that was still on its way.
      await files.settled();
      if ((without = files.bad.length > 0)) return void (fault = undefined);
      const r = await get<{ token?: string } & Doubt>("new", once({ text, name, email, trap, sure: sureOf === email, person: human, files: files.keys }, JSON.stringify([text, name, email, human]))).catch(patient);
      fault = undefined;
      if (r.token) (draft.put("new", {}), asked(r.token));
      else doubt = { at: email, ...r };
    } catch (x) {
      fault = asFault(x);
      trap = "";
      if (fault.code === "file-gone") files.clear();
    } finally {
      busy = false;
    }
  }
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
    <button class="b l" onclick={() => ((glad = false), void tick().then(() => area?.focus()))}>{t("Noch etwas fragen", "Ask something else")}</button>
  </section>
{:else}
  {#if prior}<button class="prior" onclick={back}><Icon name={prior.there ? "chat" : "back"} size={16} /><span><b>{prior.there ? t("Zur letzten Frage: Die Antwort ist da", "To the last question: the answer is here") : t("Zur letzten Frage", "To the last question")}</b>{#if prior.text}<small class="cut">{prior.text}</small>{/if}</span></button>{/if}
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
    <textarea bind:this={area} bind:value={text} rows="3" required aria-invalid={lack === "text"} onpaste={files.paste} aria-label={t("Die Frage", "The question")} placeholder={t("Worum geht es? Eine Bestellnummer hilft, wenn es eine gibt.", "What is it about? An order number helps, if there is one.")}></textarea>
    {#if files.list.length || files.over}<div class="pad"><Clip {files} list /></div>{/if}
    <div aria-live="polite">
      {#if found.length && step === 1}
        <div class="found">
          <p class="small t2">{t("Vielleicht ist das schon die Antwort:", "Perhaps this is the answer already:")}</p>
          <Answers list={found} first {enough} />
        </div>
      {/if}
    </div>
    {#if step === 2}
      <div class="two">
        <label class="field"><span>{human ? t("E-Mail oder Telefonnummer", "Email or phone number") : t("E-Mail für die Antwort", "Email for the answer")}</span><input type="email" required aria-invalid={!!lack && lack !== "text"} inputmode={human ? "text" : "email"} autocomplete="email" bind:value={email} bind:this={mailField} /></label>
        <label class="field"><span>{t("Name", "Name")}</span><input autocomplete="name" bind:value={name} /></label>
      </div>
      <input class="trap" tabindex="-1" autocomplete="off" aria-hidden="true" bind:value={trap} name="leave-empty" />
    {/if}
    {#if doubt && doubt.at === email}<DoubtOf {doubt} {email} {busy} swap={(a) => ((email = a), (doubt = undefined), void ask())} keep={() => ((sureOf = email), (doubt = undefined), void ask())} edit={() => ((doubt = undefined), mailField?.focus(), mailField?.select())} />{/if}
    {#if without && files.bad.length}<Without {files} go={() => ((without = false), void ask())} />{/if}
    {#if text.length > MOST}<p class="small pad long" role="status">{t(`Das sind ${num(text.length)} Zeichen, ${num(MOST)} gehen auf einmal. Der Rest passt als Datei dazu.`, `That is ${num(text.length)} characters, ${num(MOST)} work at once. The rest fits in as a file.`)}</p>{/if}
    {#if fault}<div class="pad"><Fault {fault} small /></div>{/if}
    {#if lack}
      <p class="lack" role="alert">
        {#if lack === "text"}{files.list.length ? t("Ein Satz dazu fehlt noch: Worum geht es?", "One sentence is still missing: what is it about?") : t("Worum geht es? Ein Satz genügt.", "What is it about? One sentence is enough.")}
        {:else if lack === "to"}{human ? t("Wohin soll die Antwort? Eine Mailadresse oder eine Telefonnummer fehlt noch.", "Where should the answer go? A mail address or a phone number is still missing.") : t("Wohin soll die Antwort? Die Mailadresse fehlt noch.", "Where should the answer go? The mail address is still missing.")}
        {:else if lack === "tel"}{t("Das ist eine Telefonnummer. Soll dort ein Mensch anrufen?", "This is a phone number. Should a person call there?")} <button type="button" class="b" onclick={() => ((human = true), void ask())}>{t("Ja, bitte anrufen", "Yes, please call")}</button>
        {:else}{t("Da fehlt noch etwas. Eine Mailadresse sieht aus wie lena@beispiel.de.", "Something is still missing. A mail address looks like lena@example.com.")}{/if}
      </p>
    {/if}
    <div class="foot" hidden={doubt?.at === email}><!-- the doubt has its own ways on -->
      <Clip {files} />
      <p class="small mute">{human ? (step === 2 && isTel ? t("Dort ruft ein Mensch an.", "A person will call there.") : t("Das beantwortet ein Mensch.", "A person answers this.")) : t("Zuerst antwortet unsere KI. Ist sie unsicher, übernimmt ein Mensch.", "Our AI answers first. When it is unsure, a person takes over.")}</p>
      <button class="b p l" disabled={busy}>{busy ? (files.busy ? t(`Lädt hoch, ${files.part} %`, `Uploading, ${files.part} %`) : t("Wird gesendet", "Sending")) : step === 2 ? t("Fragen", "Ask") : found.length ? t("Trotzdem fragen", "Ask anyway") : t("Weiter", "Next")}{#if !busy}<Icon name="arrow" size={14} />{/if}</button>
    </div>
  </form>
  <div class="ways small">
    <button type="button" class="lk" onclick={() => ((human = !human), (step === 2 ? mailField : area)?.focus())}><Icon name={human ? "ai" : "user"} size={16} />{human ? t("Doch zuerst die KI", "The AI first after all") : t("Lieber gleich mit einem Menschen", "Rather a person right away")}</button>
    {#if house.phone}<a class="lk" href="tel:{house.phone.replace(/[^\d+]/g, "")}"><Icon name="phone" size={16} />{house.phone}</a>{/if}
  </div>
  {#if later.length}<Notices list={later} />{/if}
  {#if house.often?.length && !text.trim() && step === 1}
    <section class="often">
      <h2>{t("Oft gefragt", "Often asked")}</h2>
      <Answers list={house.often} {enough} />
    </section>
  {/if}
{/if}

<style>
  .ask {
    display: grid;
    gap: 12px;
    padding: 8px;
    border-radius: var(--r-card);
    background: var(--surface);
    box-shadow: 0 0 0 1px var(--hl), 0 20px 60px -30px color-mix(in oklch, #000 40%, transparent);
  }
  .ask > :global(div:empty) {
    display: none;
  }
  .prior {
    display: flex;
    align-items: center;
    gap: 12px;
    justify-self: start;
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
  .prior:hover {
    background: var(--tint2);
  }
  .prior > :global(svg) {
    flex: none;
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
    padding: 16px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    box-shadow: inset 0 0 0 1px var(--edge);
    color: var(--ink);
    font: inherit;
    font-size: 1.125rem;
    line-height: 1.5;
    resize: none;
    field-sizing: content;
  }
  textarea:focus-visible {
    outline-offset: 0;
  }
  .lack {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    padding: 0 8px;
    font-weight: 500;
    line-height: 1.45;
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
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
    gap: 12px;
    padding: 0 8px;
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

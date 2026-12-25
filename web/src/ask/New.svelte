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
  import { Files } from "./files.svelte.ts";
  import { get, inside, once, patient, type House, type Shown } from "./net.ts";
  import Without from "./Without.svelte";

  let { house, asked, before, back }: { house: House; asked: (token: string) => void; /** There is an earlier question to go back to. */ before?: boolean; back?: () => void } = $props();
  let text = $state(""), name = $state(""), email = $state(""), trap = $state(""), step = $state(1), busy = $state(false), over = $state(false);
  let fault = $state.raw<Wrong>(), found = $state.raw<Shown[]>([]), glad = $state(false);
  let mailField = $state<HTMLInputElement>(), area = $state<HTMLTextAreaElement>();
  const files = new Files(), MOST = 20000; // as the server takes it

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
    step = 1;
    files.clear();
  }
  $effect(() => {
    if (inside && matchMedia("(hover: hover)").matches) area?.focus({ preventScroll: true });
  });

  // An address nothing arrives at, or one letter away from one everybody knows: asked before, not after.
  let doubt = $state.raw<{ at: string; meant?: string; dead?: boolean }>();
  const swap = (a: string) => ((email = a), (doubt = undefined), void ask());
  // The way was cut: what they sent goes off by itself once it is there again.
  const retry = () => fault?.code === "away" && void ask(doubt?.at !== email && sureOf === email, true);
  $effect(() => {
    if (fault?.code !== "away") return;
    const i = setInterval(retry, 10_000);
    return () => clearInterval(i);
  });
  let sureOf = ""; // the address they said is right
  let without = $state(false); // a file would stay behind: that is asked, not done silently
  async function ask(sure = false, bare = false) {
    if (busy || files.busy) return;
    if (step === 1) {
      step = 2;
      await tick();
      mailField?.focus();
      return;
    }
    if (sure) sureOf = email;
    busy = true;
    if (fault?.code !== "away") fault = undefined;
    without = false;
    try {
      if (files.bad.length && !bare) {
        await files.again();
        if ((without = files.bad.length > 0)) return;
      }
      const r = await get<{ token: string; meant?: string; dead?: boolean }>("new", once({ text, name, email, trap, sure, files: files.keys })).catch(patient);
      fault = undefined;
      if (r.token) asked(r.token);
      else doubt = { at: email, ...r };
    } catch (x) {
      fault = asFault(x);
      trap = "";
    } finally {
      busy = false;
    }
  }
</script>

<svelte:window ononline={retry} />
{#if glad}
  <section class="glad" role="status">
    <Mascot mood="happy" size={64} />
    <h1>{t("Schön, dann ist alles klar.", "Great, all sorted then.")}</h1>
    <button class="b l" onclick={() => ((glad = false), void tick().then(() => area?.focus()))}>{t("Noch etwas fragen", "Ask something else")}</button>
  </section>
{:else}
  {#if before}<button class="lk small back" onclick={back}>{t("Zurück zur letzten Frage", "Back to the last question")}</button>{/if}
  <h1 tabindex="-1" lang={house.hello ? house.lang : undefined}>{house.hello || t("Wie können wir helfen?", "How can we help?")}</h1>
  <form
    class={["ask", over && "over"]}
    onsubmit={(e) => (e.preventDefault(), void ask())}
    ondragover={(e) => (e.preventDefault(), (over = true))}
    ondragleave={() => (over = false)}
    ondrop={(e) => (e.preventDefault(), (over = false), void files.add(e.dataTransfer?.files))}
  >
    <textarea bind:this={area} bind:value={text} rows="3" required onpaste={files.paste} aria-label={t("Die Frage", "The question")} placeholder={t("Worum geht es? Eine Bestellnummer hilft, wenn es eine gibt.", "What is it about? An order number helps, if there is one.")}></textarea>
    {#if files.list.length}<div class="pad"><Clip {files} list /></div>{/if}
    <div aria-live="polite">
      {#if found.length && step === 1}
        <div class="found">
          <p class="small t2">{t("Vielleicht ist das schon die Antwort:", "Perhaps this is the answer already:")}</p>
          <Answers list={found} first {enough} lang={house.lang} />
        </div>
      {/if}
    </div>
    {#if step === 2}
      <div class="two">
        <label class="field"><span>{t("E-Mail für die Antwort", "Email for the answer")}</span><input type="email" required autocomplete="email" bind:value={email} bind:this={mailField} /></label>
        <label class="field"><span>{t("Name", "Name")}</span><input autocomplete="name" bind:value={name} /></label>
      </div>
      <input class="trap" tabindex="-1" autocomplete="off" aria-hidden="true" bind:value={trap} name="leave-empty" />
    {/if}
    {#if doubt && doubt.at === email}
      <div class="lost" role="alert">
        <Mascot mood="think" size={44} />
        <div>
          <p class="b1">{doubt.meant ? t(`Ist ${doubt.meant} gemeint?`, `Did you mean ${doubt.meant}?`) : t("Stimmt die Mailadresse?", "Is the mail address right?")}</p>
          <p class="t2">{doubt.dead ? t(`Bei ${email.split("@")[1]} kommt keine Mail an, unsere Antwort ginge verloren.`, `No mail arrives at ${email.split("@")[1]}, our answer would be lost.`) : t(`Da steht ${email}. Nur mit der richtigen Adresse kommt die Antwort an.`, `It says ${email}. The answer only arrives with the right address.`)}</p>
          <div class="acts">
            {#if doubt.meant}<button type="button" class="b p l" disabled={busy} onclick={() => swap(doubt!.meant!)}>{t("Ja, genau", "Yes, exactly")}</button>{:else}<button type="button" class="b p l" onclick={() => ((doubt = undefined), mailField?.focus(), mailField?.select())}>{t("Adresse ändern", "Change the address")}</button>{/if}
            <button type="button" class="b l" disabled={busy} onclick={() => ask(true)}>{t("Sie stimmt so", "It is right as it is")}</button>
          </div>
        </div>
      </div>
    {/if}
    {#if without && files.bad.length}<Without {files} {busy} go={() => ask(false, true)} />{/if}
    {#if text.length > MOST}<p class="small pad long" role="status">{t(`Das sind ${num(text.length)} Zeichen, ${num(MOST)} gehen auf einmal. Lass etwas weg, oder häng es als Datei an.`, `That is ${num(text.length)} characters, ${num(MOST)} work at once. Leave something out, or attach it as a file.`)}</p>{/if}
    {#if fault}<div class="pad"><Fault {fault} small /></div>{/if}
    <div class="foot">
      <Clip {files} />
      <p class="small mute">{t("Zuerst antwortet unsere KI. Ein Mensch übernimmt, wenn sie unsicher ist oder wenn es gewünscht ist.", "Our AI answers first. A person takes over when it is unsure, or on request.")}</p>
      <button class="b p l" disabled={!text.trim() || text.length > MOST || busy || files.busy || doubt?.at === email}>{step === 2 ? t("Fragen", "Ask") : found.length ? t("Trotzdem fragen", "Ask anyway") : t("Weiter", "Next")}<Icon name="arrow" size={14} /></button>
    </div>
  </form>
  {#if house.often?.length && !text.trim() && step === 1}
    <section class="often">
      <h2>{t("Oft gefragt", "Often asked")}</h2>
      <Answers list={house.often} {enough} lang={house.lang} />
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
  .back {
    justify-self: start;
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
    outline: none;
    resize: none;
    field-sizing: content;
  }
  textarea:focus-visible {
    box-shadow: inset 0 0 0 2px var(--ink);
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
  .foot p {
    flex: 1;
    max-width: 46ch;
    margin-right: auto;
    line-height: 1.4;
  }
  .foot > :global(.b) {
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
      flex: 1 1 200px;
    }
    .foot > .b {
      width: 100%;
      justify-content: center;
    }
  }
</style>

<script lang="ts">
  // How a question went on: what was said, who is next, and a way to write
  // on. It looks again by itself: often while the answer is written, seldom later.
  import { asFault, type Fault as Wrong } from "@cell/app/api";
  import Fault from "@cell/app/Fault.svelte";
  import { day, num, t, time } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick } from "svelte";
  import Clip from "./Clip.svelte";
  import { Files } from "./files.svelte.ts";
  import { about, get, once, parts, patient, type Asked } from "./net.ts";
  import Without from "./Without.svelte";

  let { token, anew, led = false, company = $bindable("") }: { token: string; anew: () => void; /** One came here from another view of this page. */ led?: boolean; company?: string } = $props();
  let asked = $state.raw<Asked>(), fault = $state.raw<Wrong>(), busy = $state(false);
  let more = $state(""), other = $state(""), moved = $state(false), end = $state<HTMLElement>();
  const files = new Files(), MOST = 20000; // as the server takes it
  const down = () => void tick().then(() => end?.scrollIntoView({ block: "end", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }));
  let looks = 0;
  $effect(() => {
    let on = true, wait: ReturnType<typeof setTimeout>;
    looks = 0;
    const look = async () => {
      try {
        const a = await get<Asked>("at/" + token);
        if (!on) return;
        const fresh = (asked?.turns.length ?? 0) < a.turns.length, began = !asked;
        asked = a;
        company = a.company;
        // Our word got lost, theirs did not: it stands there already.
        if (fault?.code === "away") {
          const x = sent;
          fault = undefined;
          if (x?.text && a.turns.findLast((x) => x.mine)?.text === x.text.trim()) settle();
          else if (x && more.startsWith(x.text ?? "")) void tell(x, true); // the way is there again
        }
        if (began && led) void tick().then(() => head1?.focus({ preventScroll: true }));
        if (fresh && looks) down();
      } catch (e) {
        if (!on) return;
        if (!asked) fault = asFault(e);
        if (asFault(e).status === 404) return;
      }
      looks++;
      const s = asked?.state === "working" ? Math.min(10, 1.5 + looks / 8) : 25;
      if (!document.hidden) wait = setTimeout(look, s * 1000);
    };
    const back = () => !document.hidden && (clearTimeout(wait), void look());
    document.addEventListener("visibilitychange", back);
    void look();
    return () => ((on = false), clearTimeout(wait), document.removeEventListener("visibilitychange", back));
  });

  // What goes along is what stands there now. What one types while it is on its way stays.
  type Said = { text?: string; files?: string[]; email?: string; happy?: number; person?: boolean };
  let without = $state.raw<Said>(), head1 = $state<HTMLElement>();
  async function tell(body: Said, bare = false) {
    if (busy || files.busy) return;
    without = undefined;
    if (bare && !body.text?.trim() && !body.files?.length && !body.person && !body.happy) return;
    busy = true;
    fault = undefined;
    try {
      if (body.files && files.bad.length && !bare) {
        await files.again();
        body = { ...body, files: files.keys };
        if (files.bad.length) return void (without = body);
      }
      sent = body;
      asked = await get<Asked>("at/" + token, once(body)).catch(patient);
      settle();
      moved = "email" in body;
      if (moved) other = "";
      looks = 0;
      if (body.person || body.happy || moved) void tick().then(() => head1?.focus({ preventScroll: true })); // the button is gone, and the headline says what now
      down();
    } catch (x) {
      fault = asFault(x);
    } finally {
      busy = false;
    }
  }
  let sent: Said | undefined;
  /** What went is no longer waiting to be sent. */
  function settle() {
    if (sent?.text && more.startsWith(sent.text)) more = more.slice(sent.text.length).trimStart();
    if (sent?.files) files.clear(sent.files);
    sent = undefined;
  }
  const along = () => (more.trim() || files.list.length ? { text: more, files: files.keys } : {});
  const add = () => (more.trim() || files.list.length) && more.length <= MOST && void tell({ text: more, files: files.keys });
  const last = $derived(asked?.turns.at(-1));
  // Whoever wrote a mail comes here from its last line: did it help, or rather a person?
  const judge = $derived(!!asked && !asked.shut && asked.state === "answered" && !asked.happy && (asked.byMail ? !last?.mine : !!last && !last.mine));
  const head = $derived(
    !asked ? "" : asked.shut ? (asked.state === "working" || asked.state === "people" ? t("Wir antworten dir per Mail.", "We answer you by mail.") : t("Unsere Antwort ist in der Mail.", "Our answer is in the mail.")) : asked.happy > 0 && asked.state !== "working" && asked.state !== "people" ? t("Schön, dass es geholfen hat.", "Good to hear it helped.") : asked.state === "working" ? t("Moment, ich lese nach.", "One moment, I am looking it up.") : asked.state === "people" ? t("Das liest jetzt ein Mensch.", "A person is reading this now.") : asked.byMail && judge ? t("Hat unsere Antwort geholfen?", "Did our answer help?") : asked.turns.some((x) => !x.mine) ? t("Hier ist die Antwort.", "Here is the answer.") : t("Danke, das ist angekommen.", "Thank you, it arrived."),
  );
  const wait = $derived(asked?.usually ? t(` Meist dauert das ${about(asked.usually)}.`, ` It usually takes ${about(asked.usually)}.`) : "");
</script>

{#if fault && !asked}<section class="card" data-seen><Fault {fault}><button class="b p" onclick={anew}>{t("Neue Frage stellen", "Ask a new question")}</button></Fault></section>
{:else if asked}
  <h1 tabindex="-1" bind:this={head1}>{head}</h1>
  {#if asked.byMail && !asked.turns.length && judge}<p class="t2 lead">{t("Sie steht in unserer Mail. Hier zeigen wir sie nicht, damit sie niemand sonst liest.", "It is in our mail. We do not show it here, so nobody else reads it.")}</p>{/if}
  {#if asked.shut}<p class="t2 lead">{t(`Sie geht an ${asked.mail}. Hier zeigen wir sie nicht, damit sie niemand sonst liest. Fehlt noch etwas, antworte einfach auf die Mail.`, `It goes to ${asked.mail}. We do not show it here, so nobody else reads it. If something is missing, just reply to the mail.`)}</p>{/if}
  <ol aria-live="polite">
    {#each asked.turns as x, i (i)}
      <li class:mine={x.mine}>
        <p class="by small">{x.mine ? t("Gefragt", "Asked") : x.ai ? t("Beantwortet von unserer KI", "Answered by our AI") : x.by ? t(`${x.by} von ${company}`, `${x.by} from ${company}`) : company}, {day(x.at)}, {time(x.at)}</p>
        <div class="bub">{#each parts(x.text) as p, k (k)}{#if k % 2}<a href={p} rel="noreferrer" target="_blank">{p}</a>{:else}{p}{/if}{/each}{#if x.files?.length}<ul class="files">{#each x.files as f (f.id)}{@const at = `/ask/api/at/${token}/file/${f.id}`}<li>{#if f.mime.startsWith("image/")}<a href={at} target="_blank" rel="noreferrer"><img src={at} alt={f.name} loading="lazy" /></a>{:else}<a class="file" href={at} target="_blank" rel="noreferrer"><Icon name="clip" size={14} />{f.name}</a>{/if}</li>{/each}</ul>{/if}</div>
      </li>
    {/each}
    {#if asked.shut}<!-- said above -->
    {:else if asked.state === "working"}<li class="think"><Mascot mood="think" size={44} /><p class="t2">{t("Das dauert meist unter einer Minute. Die Antwort kommt auch per Mail, die Seite kann also zu.", "It usually takes less than a minute. The answer comes by mail too, so the page can be closed.")}</p></li>
    {:else if asked.state === "people"}<li class="think"><Mascot mood="listen" size={44} /><p class="t2">{asked.byMail ? t(`Die Antwort kommt per Mail an ${asked.mail}.`, `The answer comes by mail to ${asked.mail}.`) : asked.mail ? t(`Die Antwort erscheint hier und geht an ${asked.mail}.`, `The answer appears here and goes to ${asked.mail}.`) : t("Die Antwort erscheint hier.", "The answer appears here.")}{wait}</p></li>{/if}
  </ol>
  {#if judge}
    <div class="acts"><button class={["b l", !asked.lost && "p"]} disabled={busy} onclick={() => tell({ happy: 1 })}><Icon name="check" size={14} />{t("Das hat geholfen", "That helped")}</button>{#if last?.ai || asked.byMail}<button class="b l" disabled={busy} onclick={() => tell({ person: true, ...along() })}>{t("Lieber mit einem Menschen", "Rather a person")}</button>{:else}<button class="b l" disabled={busy} onclick={() => tell({ happy: -1, ...along() })}>{t("Das hat nicht geholfen", "That did not help")}</button>{/if}</div>
  {/if}
  {#if asked.lost && !asked.shut}
    <form class="lost" onsubmit={(e) => (e.preventDefault(), other.trim() && void tell({ email: other.trim() }))}>
      <Mascot mood="worry" size={44} />
      <div>
        <p class="b1">{t(`Unsere Mail an ${asked.mail} kam nicht an.`, `Our mail to ${asked.mail} did not arrive.`)}</p>
        <p class="t2">{t("Die Antwort steht hier. Mit der richtigen Adresse schicken wir sie noch einmal.", "The answer is here. With the right address we send it once more.")}</p>
        <div class="more"><input class="in" type="email" autocomplete="email" bind:value={other} placeholder={t("Richtige Mailadresse", "The right mail address")} aria-label={t("Richtige Mailadresse", "The right mail address")} /><button class="b p l" disabled={!other.trim() || busy}>{t("Dorthin schicken", "Send it there")}</button></div>
      </div>
    </form>
  {:else if moved}
    <p class="moved" role="status"><Icon name="check" size={16} />{t(`Danke. Die Antwort geht jetzt an ${asked.mail}.`, `Thank you. The answer now goes to ${asked.mail}.`)}</p>
  {/if}
  {#if fault}<Fault {fault} small />{/if}
  {#if !asked.shut}<form class="on" onsubmit={(e) => (e.preventDefault(), add())}>
    <Clip {files} list />
    {#if without && files.bad.length}<Without {files} {busy} go={() => tell(without!, true)} />{/if}
    {#if more.length > MOST}<p class="small long" role="status">{t(`Das sind ${num(more.length)} Zeichen, ${num(MOST)} gehen auf einmal. Lass etwas weg, oder häng es als Datei an.`, `That is ${num(more.length)} characters, ${num(MOST)} work at once. Leave something out, or attach it as a file.`)}</p>{/if}
    <div class="more"><textarea class="in" rows="1" bind:value={more} onpaste={files.paste} onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && (e.preventDefault(), add())} placeholder={t("Noch etwas dazu", "Something more")} aria-label={t("Noch etwas dazu schreiben", "Write something more")}></textarea><Clip {files} /><button class="b l" disabled={(!more.trim() && !files.list.length) || more.length > MOST || files.busy || busy}>{t("Senden", "Send")}</button></div>
  </form>{/if}
  <p class="small mute foot" bind:this={end}><span>{t(`Anfrage ${asked.number}. Diese Seite sieht nur, wer den Link hat.`, `Request ${asked.number}. Only people with the link see this page.`)}</span><button class="lk" onclick={anew}>{t("Etwas anderes fragen", "Ask something else")}</button></p>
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
    line-height: 22px;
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
    .on .more {
      flex-wrap: wrap;
      justify-content: space-between;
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

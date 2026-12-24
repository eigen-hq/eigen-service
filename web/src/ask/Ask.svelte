<script lang="ts">
  // Where customers ask: one field, and the answer appears right here. The
  // same address later shows how it went on. A card here carries data-seen
  // itself: the frame that sets it as cards scroll in is not on this page.
  import { asFault, Fault as Wrong } from "@cell/app/api";
  import Aurora from "@cell/app/Aurora.svelte";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { lang, t, time, day } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick } from "svelte";

  type House = { company: string; hello: string; open: boolean; website: string };
  type Asked = { number: number; state: "working" | "people" | "answered" | "done"; turns: { mine: boolean; by?: string; ai?: boolean; text: string; at: string }[]; mail?: string; lost?: boolean; happy: number; company: string };
  async function get<O>(path: string, body?: object): Promise<O> {
    let res: Response;
    try {
      res = await fetch("/ask/api/" + path, { method: body ? "POST" : "GET", headers: { "Accept-Language": lang, ...(body && { "Content-Type": "application/json" }) }, body: body && JSON.stringify(body) });
    } catch {
      throw new Wrong({ error: t("Das Internet ist gerade weg.", "The internet is gone right now."), code: "away", next: t("Der Text bleibt stehen. Bitte gleich noch einmal versuchen.", "Your text stays. Please try again in a moment.") });
    }
    if (res.status === 429) throw new Wrong({ error: t("Das ging etwas schnell.", "That was a little fast."), code: "wait", next: t("Bitte in einer Minute noch einmal versuchen.", "Please try again in a minute.") });
    const out = await res.json().catch(() => ({ error: t("Das hat gerade nicht geklappt.", "That did not work just now."), next: t("Bitte gleich noch einmal versuchen.", "Please try again in a moment.") }));
    if (!res.ok) throw new Wrong(out, res.status);
    return out as O;
  }

  let token = $state(location.pathname.split("/")[2] ?? "");
  let house = $state.raw<House>(), asked = $state.raw<Asked>(), fault = $state.raw<Wrong>();
  let text = $state(""), name = $state(""), email = $state(""), trap = $state(""), more = $state(""), step = $state(1), busy = $state(false);
  let mailField = $state<HTMLInputElement>(), end = $state<HTMLElement>();
  const company = $derived(asked?.company || house?.company || "");
  $effect(() => {
    document.documentElement.lang = lang;
    document.title = company || t("Frage stellen", "Ask");
  });
  void get<House>("house").then((h) => (house = h), (e) => (fault = asFault(e)));

  // It looks again by itself: often while the answer is written, seldom later.
  let looks = 0;
  $effect(() => {
    if (!token) return;
    let on = true, wait: ReturnType<typeof setTimeout>;
    looks = 0;
    const look = async () => {
      try {
        const a = await get<Asked>("at/" + token);
        if (!on) return;
        const fresh = (asked?.turns.length ?? 0) < a.turns.length;
        asked = a;
        fault = undefined;
        if (fresh && looks) void tick().then(() => end?.scrollIntoView({ block: "end", behavior: "smooth" }));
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

  // An address nothing arrives at, or one letter away from one everybody knows: asked before, not after.
  let doubt = $state.raw<{ at: string; meant?: string; dead?: boolean }>(), other = $state(""), moved = $state(false);
  const swap = (a: string) => ((email = a), (doubt = undefined), void ask());
  const send = (e: SubmitEvent) => (e.preventDefault(), ask());
  async function ask(sure = false) {
    if (step === 1) {
      step = 2;
      await tick();
      mailField?.focus();
      return;
    }
    busy = true;
    fault = undefined;
    try {
      const r = await get<{ token: string; meant?: string; dead?: boolean }>("new", { text, name, email, trap, sure });
      if (!r.token) {
        doubt = { at: email, ...r };
        return;
      }
      history.replaceState(null, "", "/ask/" + r.token);
      token = r.token;
    } catch (x) {
      fault = asFault(x);
      trap = "";
    } finally {
      busy = false;
    }
  }
  async function tell(body: object) {
    busy = true;
    fault = undefined;
    try {
      asked = await get<Asked>("at/" + token, body);
      moved = "email" in body;
      more = other = "";
      looks = 0;
      void tick().then(() => end?.scrollIntoView({ block: "end", behavior: "smooth" }));
    } catch (x) {
      fault = asFault(x);
    } finally {
      busy = false;
    }
  }
  const last = $derived(asked?.turns.at(-1));
  // A web address in an answer opens; everything else stays plain text.
  const parts = (s: string) => s.split(/(https?:\/\/[^\s<>"]+[^\s<>".,;:!?)])/g);
</script>

<div class="light" aria-hidden="true"><Aurora mood="ok" /></div>
<main>
  <header><Avatar name={company || "?"} company size={36} /><b>{company}</b>{#if house?.website}<a class="lk small" href={/^https?:/.test(house.website) ? house.website : "https://" + house.website}>{t("Zur Website", "To the website")}</a>{/if}</header>

  {#if token}
    {#if fault && !asked}<section class="card" data-seen><Fault {fault}><a class="b p" href="/ask">{t("Neue Frage stellen", "Ask a new question")}</a></Fault></section>
    {:else if asked}
      <h1>{asked.state === "working" ? t("Moment, ich lese nach.", "One moment, I am looking it up.") : asked.state === "people" ? t("Das liest jetzt ein Mensch.", "A person is reading this now.") : asked.happy > 0 ? t("Schön, dass es geholfen hat.", "Good to hear it helped.") : asked.turns.some((x) => !x.mine) ? t("Hier ist die Antwort.", "Here is the answer.") : t("Danke, das ist angekommen.", "Thank you, it arrived.")}</h1>
      <ol aria-live="polite">
        {#each asked.turns as x, i (i)}
          <li class:mine={x.mine}>
            <p class="by small">{x.mine ? t("Gefragt", "Asked") : x.ai ? t("Beantwortet von unserer KI", "Answered by our AI") : x.by ? t(`${x.by} von ${company}`, `${x.by} from ${company}`) : company}, {day(x.at)}, {time(x.at)}</p>
            <div class="bub">{#each parts(x.text) as p, k (k)}{#if k % 2}<a href={p} rel="noreferrer" target="_blank">{p}</a>{:else}{p}{/if}{/each}</div>
          </li>
        {/each}
        {#if asked.state === "working"}<li class="think"><Mascot mood="think" size={44} /><p class="t2">{t("Das dauert meist unter einer Minute. Die Antwort kommt auch per Mail, die Seite kann also zu.", "It usually takes less than a minute. The answer comes by mail too, so the page can be closed.")}</p></li>
        {:else if asked.state === "people"}<li class="think"><Mascot mood="listen" size={44} /><p class="t2">{asked.mail ? t(`Die Antwort erscheint hier und geht an ${asked.mail}.`, `The answer appears here and goes to ${asked.mail}.`) : t("Die Antwort erscheint hier.", "The answer appears here.")}</p></li>{/if}
      </ol>
      {#if last && !last.mine && asked.state === "answered" && !asked.happy}
        <div class="acts"><button class={["b l", !asked.lost && "p"]} disabled={busy} onclick={() => tell({ happy: 1 })}><Icon name="check" size={14} />{t("Das hat geholfen", "That helped")}</button>{#if last.ai}<button class="b l" disabled={busy} onclick={() => tell({ person: true })}>{t("Lieber mit einem Menschen", "Rather a person")}</button>{:else}<button class="b l" disabled={busy} onclick={() => tell({ happy: -1 })}>{t("Das hat nicht geholfen", "That did not help")}</button>{/if}</div>
      {/if}
      {#if asked.lost}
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
      <form class="more" onsubmit={(e) => (e.preventDefault(), more.trim() && void tell({ text: more }))}><input class="in" bind:value={more} placeholder={t("Noch etwas dazu schreiben", "Write something more")} aria-label={t("Noch etwas dazu schreiben", "Write something more")} /><button class="b l" disabled={!more.trim() || busy}>{t("Senden", "Send")}</button></form>
      <p class="small mute" bind:this={end}>{t(`Anfrage ${asked.number}. Diese Seite sieht nur, wer den Link hat.`, `Request ${asked.number}. Only people with the link see this page.`)}</p>
    {:else}<div class="wait" style:height="220px"></div>{/if}
  {:else if house && !house.open}
    <h1>{t("Hier kann man gerade nicht fragen.", "Nobody can ask here right now.")}</h1>
    <p class="lead">{t("Per Mail sind wir erreichbar.", "You can reach us by mail.")}</p>
  {:else if house}
    <h1>{house.hello || t("Wie können wir helfen?", "How can we help?")}</h1>
    <form class="ask" onsubmit={send}>
      <textarea bind:value={text} rows="4" required maxlength="8000" aria-label={t("Die Frage", "The question")} placeholder={t("Worum geht es? Eine Bestellnummer hilft, wenn es eine gibt.", "What is it about? An order number helps, if there is one.")}></textarea>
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
      {#if fault}<Fault {fault} small />{/if}
      <div class="foot"><p class="small mute">{t("Zuerst antwortet unsere KI. Ein Mensch übernimmt, wenn sie unsicher ist oder wenn es gewünscht ist.", "Our AI answers first. A person takes over when it is unsure, or on request.")}</p><button class="b p l" disabled={!text.trim() || busy || doubt?.at === email}>{step === 1 ? t("Weiter", "Next") : t("Fragen", "Ask")}<Icon name="arrow" size={14} /></button></div>
    </form>
  {:else if fault}<section class="card" data-seen><Fault {fault} again={() => location.reload()} /></section>{/if}
</main>

<style>
  :global(html, body) {
    background: var(--bg-page);
  }
  .light {
    position: fixed;
    inset: 0 -48px; /* its round corners lie outside */
    z-index: 0;
    overflow: hidden;
    background: var(--bg-page);
    pointer-events: none;
  }
  main {
    position: relative;
    z-index: 1;
    display: grid;
    align-content: start;
    gap: var(--s5);
    max-width: 720px;
    min-height: 100vh;
    margin: 0 auto;
    padding: var(--s5) var(--s4) var(--s8);
  }
  header {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-bottom: clamp(24px, 9vh, 96px);
  }
  header a {
    margin-left: auto;
  }
  h1 {
    font-size: clamp(30px, 7vw, 48px);
    font-weight: var(--fw-h);
    letter-spacing: var(--tr-d);
    line-height: 1.08;
    text-wrap: balance;
  }
  .ask {
    display: grid;
    gap: 16px;
    padding: 8px;
    border-radius: var(--r-card);
    background: var(--surface);
    box-shadow: 0 0 0 1px var(--hl), 0 20px 60px -30px color-mix(in oklch, #000 40%, transparent);
  }
  textarea {
    width: 100%;
    min-height: 132px;
    padding: 16px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: 18px;
    line-height: 1.5;
    resize: none;
    field-sizing: content;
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
    justify-content: space-between;
    gap: 16px;
    padding: 0 8px 8px 16px;
  }
  .foot p {
    max-width: 44ch;
    line-height: 1.4;
  }
  ol {
    display: grid;
    gap: var(--s5);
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
  .bub a {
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
  .lost {
    display: flex;
    gap: 14px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.45;
  }
  .lost > div {
    display: grid;
    flex: 1;
    gap: 6px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .lost :is(.more, .acts) {
    margin-top: 8px;
  }
  .b1 {
    font-weight: 600;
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
  .more {
    display: flex;
    gap: 8px;
    margin-top: var(--s4);
  }
  .more .in,
  .more .b {
    height: 44px;
  }
  @media (max-width: 560px) {
    .lost .more {
      flex-wrap: wrap;
    }
    .lost .more .b {
      width: 100%;
      justify-content: center;
    }
    .foot {
      flex-wrap: wrap;
      padding-left: 8px;
    }
    .foot .b {
      width: 100%;
      justify-content: center;
    }
  }
</style>

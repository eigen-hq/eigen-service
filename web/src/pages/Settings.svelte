<script lang="ts">
  // How the agent works here: where it reads, how it writes, what it knows
  // about the company, and the page where customers ask.
  import { data, Doing, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { api } from "../api.ts";
  import Boxes from "../Boxes.svelte";
  let { me }: { me: Me } = $props();
  const house = data(() => api.getHouse(), ["house"]);
  const h = $derived(house.value);
  let about = $state(""), voice = $state(""), site = $state(""), hello = $state(""), was = "";
  $effect(() => {
    const now = h && JSON.stringify(h);
    if (!now || now === was) return;
    untrack(() => ((was = now), (about = h!.about), (voice = h!.voice), (site = h!.website), (hello = h!.hello ?? "")));
  });
  const doing = new Doing(), reading = new Doing();
  const save = (x: Parameters<typeof api.changeHouse>[0], did = t("Gemerkt.", "Kept in mind.")) => doing.do(async () => (await api.changeHouse(x), tell(did, { undo: true }), await house.again()), true);
  const read = () => reading.do(async () => (await api.readWebsite({ url: site.trim() }), tell(t("Ich lese sie. Was ich finde, steht gleich unter Themen.", "I am reading it. What I find will stand under Topics.")), await house.again()), true);
  const link = location.origin + "/ask";
  let copied = $state(false);
  const copy = async () => (await navigator.clipboard.writeText(link), (copied = true), setTimeout(() => (copied = false), 1600));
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
        <div class="tones">{#each tones as [l, v] (l)}<button class="b" aria-pressed={voice === v} onclick={() => (voice = v)}>{l}</button>{/each}</div>
        <label class="field"><span>{t("In euren Worten", "In your words")}</span><textarea bind:value={voice} placeholder={t("Wir duzen, sind freundlich und kommen schnell zum Punkt. Wir sagen Rad, nicht Fahrrad.", "We are friendly and get to the point. We say bike, not bicycle.")}></textarea></label>
        {#if voice !== h.voice}<div class="acts"><button class="b p l" disabled={doing.now} onclick={() => save({ voice })}>{t("Merken", "Keep it")}</button><button class="b l" onclick={() => (voice = h.voice)}>{t("Verwerfen", "Discard")}</button></div>{/if}
      </section>
      <section class="card form">
        <h2 class="ct"><Icon name="home" />{t("Das seid ihr", "This is you")}</h2>
        <label class="field"><span>{t("Was macht ihr?", "What do you do?")}</span><textarea bind:value={about} placeholder={t("Fahrradladen mit Werkstatt in Leipzig, seit 1998", "Bike shop with a workshop in Leeds, since 1998")}></textarea></label>
        {#if about !== h.about}<div class="acts"><button class="b p l" disabled={doing.now} onclick={() => save({ about })}>{t("Merken", "Keep it")}</button><button class="b l" onclick={() => (about = h.about)}>{t("Verwerfen", "Discard")}</button></div>{/if}
        <form class="site" onsubmit={(e) => (e.preventDefault(), site.trim() && void read())}><label class="field"><span>{t("Website, dort lese ich Preise und Zeiten nach", "Website, where I look up prices and hours")}</span><input bind:value={site} inputmode="url" placeholder="example.com" /></label><button class="b l" disabled={!site.trim() || reading.now}>{h.website && h.website === site ? t("Neu lesen", "Read again") : t("Lies sie", "Read it")}</button></form>
        {#if reading.fault}<Fault fault={reading.fault} small />{/if}
      </section>
    </div>
    <section class="card form">
      <h2 class="ct"><Icon name="globe" />{t("Eine Seite, auf der Kunden fragen", "A page where customers ask")}<button class="sw end" role="switch" aria-checked={h.page} aria-label={t("Seite für Kunden", "Page for customers")} disabled={doing.now} onclick={() => save({ page: !h.page }, h.page ? t("Die Seite ist zu.", "The page is closed.") : t("Die Seite ist offen.", "The page is open."))}></button></h2>
      <p class="t2">{h.page ? t("Verlinke sie auf eurer Website. Wer dort fragt, sieht die Antwort gleich auf der Seite und bekommt sie auch per Mail.", "Link it on your website. Whoever asks there sees the answer right on the page and gets it by mail too.") : t("Kunden stellen dort ihre Frage und bekommen die Antwort sofort, wenn ich sie allein geben darf. Sonst kommt sie per Mail.", "Customers ask their question there and get the answer at once when I may give it alone. Otherwise it comes by mail.")}</p>
      {#if h.page}
        <div class="link"><code class="cut">{link}</code><button class="b" onclick={copy}><Icon name={copied ? "check" : "copy"} size={14} />{copied ? t("Kopiert", "Copied") : t("Kopieren", "Copy")}</button><a class="b" href="/ask" target="_blank" rel="noreferrer"><Icon name="opt" size={14} />{t("Ansehen", "Look at it")}</a></div>
        <label class="field"><span>{t("Begrüßung", "Greeting")}</span><input bind:value={hello} placeholder={t("Wie können wir helfen?", "How can we help?")} onchange={() => save({ hello })} /></label>
      {/if}
    </section>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  {/if}
</div>

<style>
  .form {
    display: grid;
    gap: 14px;
    align-content: start;
  }
  .ct {
    margin-bottom: 0;
  }
  section:first-of-type .ct {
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
</style>

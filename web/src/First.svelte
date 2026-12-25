<script lang="ts">
  // The first time: say where customers write, and the rest happens by itself.
  import { data, Doing, first, t, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { api } from "./api.ts";
  import Boxes from "./Boxes.svelte";
  import Drafts from "./Drafts.svelte";
  import Papers from "./Papers.svelte";
  import Reading from "./Reading.svelte";
  let { me, drafts, again }: { me: Me; drafts: number; again: () => Promise<void> } = $props();
  let reading = $state(false);
  const house = data(() => api.getHouse(), ["house"]);
  let site = $state("");
  let read = $state(false);
  const host = $derived((house.value?.website || site).replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, ""));
  const doing = new Doing();
  const look = () =>
    doing.do(async () => {
      await api.readWebsite({ url: site.trim() });
      read = true;
      await again();
    }, true);
</script>

<div class="page">
  <header class="head">
    <Mascot mood="hello" size={84} look />
    <h1 class="headline">{t(`Hallo${me.person.name ? ` ${first(me.person.name)}` : ""}. Ich kümmere mich um eure Kunden.`, `Hello${me.person.name ? ` ${first(me.person.name)}` : ""}. I take care of your customers.`)}</h1>
    <p class="lead">{t("Ich lese, was sie schreiben, und bereite jede Antwort vor. Du liest sie und sagst ja. Was ich sicher kann, übernehme ich später allein, aber erst, wenn du es erlaubst.", "I read what they write and prepare each answer. You read it and say yes. What I can do safely I take on alone later, but only once you allow it.")}</p>
  </header>
  <Reading bind:on={reading} />
  {#if drafts && !reading}<Drafts many={drafts} />{/if}
  <section class="card ready">
    <h2 class="t-title">{t("Wohin schreiben euch Kunden?", "Where do customers write to you?")}</h2>
    <p class="t2">{t("Ich lese dort mit und antworte von derselben Adresse. Beim ersten Mal sehe ich mir auch an, wie ihr bisher geantwortet habt.", "I read there and answer from the same address. The first time I also look at how you have answered so far.")}</p>
    <Boxes {me} first />
  </section>
  <section class="card">
    <h2 class="t-title">{t("Habt ihr eine Website?", "Do you have a website?")}</h2>
    {#if read || house.value?.website}<p class="t2 ok"><Icon name="check" size={16} /><span>{t(`Bei ${host} lese ich nach. Was ich dort finde, steht unter`, `I look things up at ${host}. What I find there stands under`)} <a class="lk" href="/topics">{t("Themen", "Topics")}</a>.</span></p>
    {:else}
      <p class="t2">{t("Dort lese ich Preise, Öffnungszeiten und Versand nach, damit ich nichts erfinde.", "There I look up prices, opening hours and shipping, so I never make anything up.")}</p>
      <form onsubmit={(e) => (e.preventDefault(), site.trim() && void look())}><input class="in" bind:value={site} inputmode="url" placeholder="example.com" aria-label={t("Adresse der Website", "The website's address")} /><button class="b l" disabled={!site.trim() || doing.now}>{t("Lies sie", "Read it")}</button></form>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {/if}
  </section>
  <section class="card">
    <h2 class="t-title">{t("Oder steht schon alles in einer Datei?", "Or does it all stand in a file already?")}</h2>
    <Papers done={again} />
  </section>
</div>

<style>
  .headline {
    margin-top: var(--s4);
  }
  .card {
    display: grid;
    gap: 14px;
    max-width: 860px;
  }
  .page > :global(.card) {
    max-width: 860px;
  }
  .card .t2 {
    max-width: 64ch;
    line-height: 1.5;
  }
  form {
    display: flex;
    gap: 8px;
    max-width: 520px;
  }
  form .in,
  form .b {
    height: 44px;
  }
  .ok {
    display: flex;
    align-items: center;
    gap: 8px;
  }
</style>

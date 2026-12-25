<script lang="ts">
  // The first time: say where customers write, and the rest happens by itself.
  import { first, t, type Me } from "@cell/app";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Boxes from "./Boxes.svelte";
  import Drafts from "./Drafts.svelte";
  import Papers from "./Papers.svelte";
  import Reading from "./Reading.svelte";
  import Site from "./Site.svelte";
  let { me, drafts, again }: { me: Me; drafts: number; again: () => Promise<void> } = $props();
  let reading = $state(false);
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
    <Site {again} />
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
</style>

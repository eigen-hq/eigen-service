<script lang="ts">
  // Where customers ask, on a page of its own or in a corner of the
  // company's website. A card here carries data-seen itself: the frame that
  // sets it as cards scroll in is not on this page.
  import { asFault, type Fault as Wrong } from "@cell/app/api";
  import Aurora from "@cell/app/Aurora.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { lang, t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import { tick } from "svelte";
  import Asked from "./Asked.svelte";
  import Legal from "./Legal.svelte";
  import { get, inside, kept, parts, shut, type House } from "./net.ts";
  import Logo from "../Logo.svelte";
  import New from "./New.svelte";

  let token = $state(location.pathname.split("/")[2] || kept());
  let house = $state.raw<House>(), fault = $state.raw<Wrong>(), named = $state("");
  const company = $derived(named || house?.company || "");
  $effect(() => {
    document.documentElement.lang = lang;
    document.title = company || t("Frage stellen", "Ask");
  });
  void get<House>("house").then((h) => (house = h), (e) => (fault = asFault(e)));
  // Where one was before: a new question does not throw the last one away.
  let before = $state(kept(undefined, "ask-before")), led = $state(false);
  const turn = (x: string) => {
    token = x;
    led = true;
    scrollTo(0, 0);
    void tick().then(() => document.querySelector<HTMLElement>("main h1")?.focus({ preventScroll: true })); // what stands there now is said
  };
  const show = (x: string) => {
    if (inside) (kept(x), (before = x ? "" : token), kept(before, "ask-before"));
    else if (x) history.replaceState(null, "", "/ask/" + x);
    else ((before = token), history.pushState(null, "", "/ask"));
    turn(x);
  };
  const went = () => {
    if (inside) return;
    const x = location.pathname.split("/")[2] ?? "";
    before = x ? "" : token || before;
    turn(x);
  };
</script>

<svelte:head>{#if house?.logo}<link rel="icon" href={house.logo} />{/if}</svelte:head>
<svelte:window onpopstate={went} onkeydown={(e) => inside && e.key === "Escape" && shut()} />
<div class="light" aria-hidden="true"><Aurora mood="ok" /></div>
<main class:inside>
  <header>
    <Logo name={company} src={house?.logo} pale={house?.pale} />
    {#if inside}<button class="b q round" aria-label={t("Schließen", "Close")} onclick={shut}><Icon name="x" size={16} /></button>
    {:else if house?.website}<a class="lk small" href={/^https?:/.test(house.website) ? house.website : "https://" + house.website}>{t("Zur Website", "To the website")}</a>{/if}
  </header>
  {#each (inside && token ? [] : house?.notices) ?? [] as n (n.id)}<p class="note"><Icon name="info" size={16} /><span lang={house?.lang}>{#each parts(n.text) as p, k (k)}{#if k % 2}<a href={p} rel="noreferrer" target="_blank">{p}</a>{:else}{p}{/if}{/each}</span></p>{/each}

  {#if token}{#key token}<Asked {token} {led} bind:company={named} anew={() => show("")} />{/key}
  {:else if house && !house.open}
    <h1>{t("Hier kann man gerade nicht fragen.", "Nobody can ask here right now.")}</h1>
    <p class="lead">{t("Per Mail sind wir erreichbar", "You can reach us by mail")}{#if house.mail}: <a href="mailto:{house.mail}">{house.mail}</a>{:else}.{/if}</p>
  {:else if house}<New {house} asked={show} before={!!before} back={() => (inside ? show(before) : history.back())} />
  {:else if fault}<section class="card" data-seen><Fault {fault} again={() => location.reload()} /></section>{/if}
  {#if house}<Legal {house} />{/if}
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
    min-height: 100dvh;
    margin: 0 auto;
    padding: var(--s5) var(--s4) var(--s8);
  }
  header {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-bottom: clamp(16px, 7vh, 72px);
  }
  header > :is(a, button) {
    flex: none;
    margin-left: auto;
  }
  header .round {
    color: var(--ink);
  }
  .note {
    display: flex;
    gap: 10px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-weight: 500;
    line-height: 1.45;
  }
  .note :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .note a {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  main :global(h1) {
    font-size: clamp(1.875rem, 7vw, 3rem);
    font-weight: var(--fw-h);
    letter-spacing: var(--tr-d);
    line-height: 1.08;
    text-wrap: balance;
  }
  main :global(.lost) {
    display: flex;
    gap: 14px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.45;
  }
  main :global(.lost > div) {
    display: grid;
    flex: 1;
    gap: 6px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  main :global(.lost .acts) {
    margin-top: 8px;
  }
  main :global(.b1) {
    font-weight: 600;
  }
  .inside {
    gap: var(--s4);
    padding: 12px 16px var(--s5);
  }
  .inside header {
    position: sticky;
    z-index: 2;
    top: 0;
    margin: -12px -16px 0;
    padding: 12px 12px 12px 16px;
    background: color-mix(in oklch, var(--bg-page) 82%, transparent);
    backdrop-filter: blur(14px);
  }
  main.inside :global(h1) {
    font-size: 1.625rem;
    line-height: 1.15;
  }
</style>

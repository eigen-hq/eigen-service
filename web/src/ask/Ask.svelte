<script lang="ts">
  // Where customers ask, on a page of its own or in a corner of the
  // company's website. A card here carries data-seen itself: the frame that
  // sets it as cards scroll in is not on this page.
  import type { Fault as Wrong } from "@cell/app/api";
  import Aurora from "@cell/app/Aurora.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { t } from "./words.ts";
  import Icon from "@cell/ui/Icon.svelte";
  import { tick } from "svelte";
  import Asked from "./Asked.svelte";
  import Legal from "./Legal.svelte";
  import { own, view } from "./keep.ts";
  import { asFault, get, inside, shut, type House } from "./net.ts";
  import Logo from "../Logo.svelte";
  import New from "./New.svelte";

  // In the corner of a website they are where they were on its page before; or, days later, at the question
  // whose answer was still to come.
  const was = inside ? view.get() : undefined, last = own.all()[0];
  const first = location.pathname.split("/")[2] || (was ? was.token : inside && last?.waits ? last.token : "");
  let token = $state(first);
  let house = $state.raw<House>(), fault = $state.raw<Wrong>(), named = $state(""), headline = $state("");
  let open = $state(!inside || !new URLSearchParams(location.search).has("shut")); // the corner is made before anyone presses the button
  const company = $derived(named || house?.company || "");
  $effect(() => {
    document.title = [headline.replace(/\.$/, "") || t("Frage stellen", "Ask"), company].filter(Boolean).join(" – ");
  });
  void get<House>("house").then((h) => (house = h), (e) => (fault = asFault(e)));
  // Where one was before, and what was asked on this device: a new question throws none of them away.
  let before = $state(was?.before ?? ""), mine = $state.raw(own.all()), led = $state(false);
  const turn = (x: string) => {
    token = x;
    led = true;
    mine = own.all();
    scrollTo(0, 0);
    void tick().then(() => document.querySelector<HTMLElement>("main h1")?.focus({ preventScroll: true })); // what stands there now is said
  };
  const show = (x: string, back = false) => {
    before = x ? "" : token;
    if (inside) view.put(x, before);
    else if (x && !back) history.replaceState(null, "", "/ask/" + x);
    else history.pushState(null, "", x ? "/ask/" + x : "/ask");
    turn(x);
  };
  const asked = (x: string) => (own.put(x), show(x));
  const went = () => {
    const x = location.pathname.split("/")[2] ?? "";
    if (inside || x === token) return; // the step before is New's to go to
    before = x ? "" : token || before;
    turn(x);
  };
  // The website says when its corner opens and shuts.
  const told = (e: MessageEvent) => inside && e.source === parent && (e.data?.ask === "open" || e.data?.ask === "shut") && (open = e.data.ask === "open");
</script>

<svelte:head>{#if house?.logo}<link rel="icon" href={house.logo} />{/if}</svelte:head>
<svelte:window onpopstate={went} onmessage={told} onkeydown={(e) => inside && e.key === "Escape" && shut()} />
<div class="light" aria-hidden="true"><Aurora mood="ok" /></div>
<main class:inside>
  <header>
    {#if company || house?.logo}<Logo name={company} src={house?.logo} pale={house?.pale} />{/if}
    {#if inside}<button class="b q round" aria-label={t("Schließen", "Close")} onclick={shut}><Icon name="x" size={16} /></button>
    {:else if house?.website}<a class="lk small" href={/^https?:/.test(house.website) ? house.website : "https://" + house.website}>{t("Zur Website", "Visit our website")}</a>{/if}
  </header>
  {#if token}{#key token}<Asked {token} {led} {open} bind:company={named} {house} bind:headline anew={() => show("")} />{/key}
  {:else if house && !house.open}
    <h1>{t("Hier kann man gerade nicht fragen.", "Nobody can ask here right now.")}</h1>
    <p class="lead">{t("Per Mail sind wir erreichbar", "You can reach us by mail")}{#if house.mail}: <a href="mailto:{house.mail}">{house.mail}</a>{:else}.{/if}</p>
  {:else if house}<New {house} {asked} {mine} {before} {open} bind:headline back={(x) => show(x, true)} />
  {:else if fault}<section class="card" data-seen><Fault {fault}><button class="b p" onclick={() => location.reload()}>{t("Noch einmal", "Try again")}</button></Fault></section>{/if}
  {#if house}<Legal {house} forget={() => (own.drop(), view.put(token), (before = ""), (mine = []))} />{/if}
</main>

<style>
  :global(html, body) {
    background: var(--bg-page);
  }
  :global(html) {
    scroll-padding: 0; /* nothing lies over this page's edges */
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
    --h-l: 2.75rem; /* what one presses grows with the letters, and so do the icons */
    --h-m: 2.375rem;
    display: grid;
    grid-template-columns: minmax(0, 1fr); /* one long word does not widen the page */
    align-content: start;
    gap: var(--s5);
    max-width: 720px;
    min-height: 100dvh;
    margin: 0 auto;
    padding: var(--s5) var(--s4) var(--s8);
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    min-width: 0;
    margin-bottom: clamp(16px, 7vh, 72px);
  }
  header > :is(a, button) {
    flex: none;
    margin-left: auto;
  }
  header .round {
    color: var(--ink);
  }
  main :global(h1) {
    font-size: min(clamp(1.875rem, 7vw, 3rem), 12vw); /* with large letters its words still fit whole */
    font-weight: var(--fw-h);
    letter-spacing: var(--tr-d);
    line-height: 1.08;
    overflow-wrap: break-word;
    hyphens: auto;
    text-wrap: balance;
  }
  main :global(svg[width="12"]) {
    width: 0.75rem;
    height: 0.75rem;
  }
  main :global(svg[width="14"]) {
    width: 0.875rem;
    height: 0.875rem;
  }
  main :global(svg[width="16"]) {
    width: 1rem;
    height: 1rem;
  }
  main :global(svg[width="18"]) {
    width: 1.125rem;
    height: 1.125rem;
  }
  /* No button leaves the screen: a long one goes on in a second line. */
  main :global(.b:not(.round)) {
    max-width: 100%;
    height: auto;
    min-height: var(--h-m);
    padding-block: 6px;
    line-height: 1.25;
    white-space: normal;
  }
  main :global(.b.l:not(.round)) {
    min-height: var(--h-l);
  }
  main :global(.b.l.round) {
    height: var(--h-l);
  }
  main :global(.lost) {
    display: flex;
    flex-wrap: wrap; /* with large letters the face stands above */
    gap: 14px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.45;
  }
  main :global(.lost > div) {
    display: grid;
    flex: 1 1 13rem;
    gap: 6px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  main :global(.lost .acts) {
    margin-top: 8px;
  }
  @media (max-width: 359px) {
    main :global(.lost) {
      gap: 10px;
      padding: 14px 12px;
    }
    main :global(.lost .acts .b) {
      padding-inline: 14px;
    }
  }
  main :global(.b1) {
    font-weight: 600;
  }
  .inside {
    gap: var(--s4);
    padding: 12px 16px var(--s5);
  }
  .inside header {
    flex-wrap: nowrap;
    position: sticky;
    z-index: 2;
    top: 0;
    margin: -12px -16px 0;
    padding: 12px 12px 12px 16px;
    background: color-mix(in oklch, var(--bg-page) 82%, transparent);
    backdrop-filter: blur(14px);
  }
  main.inside :global(h1) {
    font-size: min(1.625rem, 12vw);
    line-height: 1.15;
  }
</style>

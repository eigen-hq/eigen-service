<script lang="ts">
  // The one step that helps most: the mailbox, where customers write already, then something to look things up
  // in, then the page where they ask. Who puts it off is not asked again in this browser.
  import { data, Doing, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, type Today } from "./api.ts";
  import Boxes from "./Boxes.svelte";
  import Open from "./Open.svelte";
  import Papers from "./Papers.svelte";
  import Site from "./Site.svelte";
  let { me, v, again, first = $bindable() }: { me: Me; v: Today; again: () => Promise<void>; /** Whether it asks for the first thing it needs; unknown until it knows the company. */ first?: boolean } = $props();
  const house = data(() => api.getHouse(), ["house"]);
  let later = $state(localStorage.getItem("next-later") ?? "");
  const put = (step: string) => {
    later = `${later} ${step}`.trim();
    try {
      localStorage.setItem("next-later", later);
    } catch {
      // a full or closed store: it asks again next time
    }
  };
  const step = $derived.by(() => {
    const h = house.value;
    if (!h) return "";
    if (!v.boxes.length && me.person.admin && !later.includes("box")) return "box";
    if (!h.website && !v.drafts && v.topics < 5 && !later.includes("site")) return "site";
    return !h.page && v.topics > 2 && !later.includes("page") ? "page" : "";
  });
  $effect(() => void (house.value && (first = step === "box" || step === "site")));
  const doing = new Doing();
  let opening = $state(false);
  const open = () => {
    const h = house.value!;
    if (!h.name || !h.imprint || !h.privacy) return void (opening = true);
    void doing.do(async () => {
      await api.changeHouse({ page: true });
      tell(t("Die Seite ist offen.", "The page is open."), { undo: true });
      await house.again();
    }, true);
  };
</script>

{#if step === "box"}
  <section class="card next">
    <h2 class="t-title">{t("Eure Mails kenne ich noch nicht.", "I do not know your mails yet.")}</h2>
    <p class="t2">{t("Verbinde das Postfach, an das Kunden schreiben: Dann beantworte ich sie, und lerne aus euren alten Antworten, wie ihr es macht.", "Connect the mailbox customers write to: then I answer them, and learn from your old answers how you do it.")}</p>
    <Boxes {me} first />
    <button class="b later" onclick={() => put("box")}>{t("Jetzt nicht", "Not now")}</button>
  </section>
{:else if step === "site"}
  <section class="card next">
    <h2 class="t-title">{v.topics ? t("Gib mir mehr zum Nachlesen.", "Give me more to look things up in.") : t("Noch weiß ich nichts über euch.", "I know nothing about you yet.")}</h2>
    <p class="t2">{t("So müsste ich bei fast jeder Frage dich fragen. Nenn mir eure Website: Dort lese ich Preise, Öffnungszeiten und Versand nach und schreibe die meisten Antworten gleich selbst.", "This way I would have to ask you about almost every question. Tell me your website: there I look up prices, opening hours and shipping, and write most answers myself right away.")}</p>
    <Site {again} bare />
    <Papers done={again} />
    <button class="b later" onclick={() => put("site")}>{t("Jetzt nicht", "Not now")}</button>
  </section>
{:else if step === "page"}
  <section class="card next">
    <h2 class="t-title">{t("Kunden können ihre Antwort auch sofort bekommen.", "Customers can have their answer at once, too.")}</h2>
    <p class="t2">{t("Dafür gibt es eine Seite, auf der sie fragen. Was ich sicher weiß, steht dort, noch während sie tippen. Du kannst sie jederzeit wieder schließen.", "There is a page for it where they ask. What I know for sure stands there while they are still typing. You can close it again at any time.")}</p>
    {#if opening}<Open house={house.value!} again={house.again} onclose={() => (opening = false)} />
    {:else}<div class="acts"><button class="b p" disabled={doing.now} onclick={open}>{t("Seite öffnen", "Open the page")}</button><button class="b" onclick={() => put("page")}>{t("Jetzt nicht", "Not now")}</button></div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </section>
{/if}

<style>
  .next {
    display: grid;
    gap: 14px;
    margin-bottom: var(--s5);
  }
  .t2 {
    max-width: 64ch;
    line-height: 1.5;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .later {
    justify-self: start;
  }
</style>

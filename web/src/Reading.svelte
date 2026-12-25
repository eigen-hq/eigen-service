<script lang="ts">
  // What it is reading right now, and what came of it. One line that goes
  // away by itself the day after.
  import { data, Doing, num, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { api, type Source } from "./api.ts";
  let { on = $bindable(false) }: { /** Something stands here. */ on?: boolean } = $props();
  const list = data(() => api.listSources(), ["source", "topic", "proposal"]);
  const hidden = "service.read";
  let seen = $state(Number(localStorage.getItem(hidden) ?? 0));
  const day = 86_400_000;
  const now = $derived(list.value?.sources.filter((x) => x.state === "reading" || (x.id > seen && Date.now() - Date.parse(x.at) < day)) ?? []);
  const x = $derived(now.find((x) => x.state === "reading") ?? now[0]);
  $effect(() => void (on = !!x));
  $effect(() => {
    if (x?.state !== "reading") return;
    const look = setInterval(() => void list.again(), 15_000); // a reading that is given up says nothing
    return () => clearInterval(look);
  });
  const hide = () => ((seen = Math.max(...now.map((x) => x.id))), localStorage.setItem(hidden, String(seen)));
  const doing = new Doing();
  const again = (x: Source) => doing.do(async () => (await (x.url ? api.readWebsite({ url: x.url }) : api.readDocument({ file: x.file })), await list.again()), true);
</script>

{#if x}
  <section class="card" aria-live="polite" class:on={x.state === "reading"}>
    <Mascot mood={x.state === "reading" ? "think" : x.state === "failed" ? "sorry" : "happy"} size={44} />
    <div class="says">
      {#if x.state === "reading"}
        <p class="b1">{t(`Ich lese „${x.name}“.`, `I am reading “${x.name}”.`)}</p>
        <p class="small t2">{t("Das dauert ein, zwei Minuten. Du kannst solange etwas anderes tun.", "That takes a minute or two. You can do something else meanwhile.")}</p>
      {:else if x.state === "failed"}
        <p class="b1">{t(`„${x.name}“ konnte ich nicht zu Ende lesen.`, `I could not read “${x.name}” to the end.`)}</p>
        <p class="small t2">{t("Meist antwortet dann die KI oder die Website gerade nicht. In einer Stunde versuche ich es von selbst wieder.", "Mostly the AI or the website does not answer right then. I try again by myself in an hour.")}</p>
      {:else if x.fresh.length || x.asks.length}
        <p class="b1">{x.fresh.length ? t(`Aus „${x.name}“ habe ich ${x.fresh.length === 1 ? "ein Thema" : `${num(x.fresh.length)} Themen`} gelernt.`, `I learned ${x.fresh.length === 1 ? "one topic" : `${num(x.fresh.length)} topics`} from “${x.name}”.`) : t(`In „${x.name}“ steht etwas anderes als in euren Themen.`, `“${x.name}” says something else than your topics.`)}</p>
        <p class="small t2">{x.unread ? t("Lies kurz drüber, dann nutze ich es.", "Have a quick look, then I use it.") : ""}{x.unread && x.card ? " " : ""}{x.card ? t(`${x.asks.length === 1 ? "Ein bestätigtes Thema würde" : `${num(x.asks.length)} bestätigte Themen würden`} sich ändern, aber nur mit deinem Ja.`, `${x.asks.length === 1 ? "One confirmed topic" : `${num(x.asks.length)} confirmed topics`} would change, but only with your yes.`) : ""}{!x.unread && !x.card ? t("Du hast alles angesehen.", "You have looked at all of it.") : ""}</p>
      {:else if !list.value?.topics}
        <p class="b1">{t(`In „${x.name}“ habe ich nichts gefunden, was Kunden fragen könnten.`, `I found nothing in “${x.name}” that customers might ask about.`)}</p>
        <p class="small t2">{x.url ? t("Manche Websites zeigen ihren Text erst im Browser, dann sehe ich ihn nicht. Gib mir eine Datei, oder sag mir unten das Wichtigste in ein paar Sätzen.", "Some websites show their text only in a browser, and then I do not see it. Give me a file, or tell me what matters below in a few sentences.") : t("Sag mir unten das Wichtigste in ein paar Sätzen: Preise, Zeiten, was ihr oft gefragt werdet.", "Tell me what matters below in a few sentences: prices, hours, what you are often asked.")}</p>
      {:else}
        <p class="b1">{t(`In „${x.name}“ stand nichts, was mir noch fehlt.`, `There was nothing in “${x.name}” I did not know yet.`)}</p>
        <p class="small t2">{t("Steht dort doch etwas Wichtiges? Dann sag es mir unten in einem Satz.", "Is something important in it after all? Then tell me below in a sentence.")}</p>
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
    {#if x.state !== "reading"}
      <div class="acts">
        {#if x.state === "failed"}{#if x.url || x.file}<button class="b p l" disabled={doing.now} onclick={() => again(x)}>{t("Noch einmal", "Once more")}</button>{/if}
        {:else}{#if x.unread}<a class="b p l" href={x.fresh.length === 1 ? `/topics/${x.fresh[0]}` : "/topics"}>{t("Neues ansehen", "See what is new")}</a>{/if}{#if x.card}<a class="b l" class:p={!x.unread} href="/?card=c{x.card}">{t("Änderung ansehen", "See the change")}</a>{/if}{/if}
        <button class="b l x" aria-label={t("Ausblenden", "Hide")} onclick={hide}><Icon name="x" size={14} /></button>
      </div>
    {/if}
  </section>
{/if}

<style>
  .card {
    display: flex;
    align-items: center;
    gap: var(--s3) var(--s4);
  }
  .says {
    display: grid;
    gap: 2px;
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .acts {
    display: flex;
    gap: 8px;
  }
  @media (max-width: 720px) {
    .card {
      flex-wrap: wrap;
    }
    .says {
      flex-basis: calc(100% - 44px - var(--s4));
    }
  }
</style>

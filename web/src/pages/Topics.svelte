<script lang="ts">
  // What customers ask and what of it the agent may do alone. First what
  // wants a yes; the length is how many asked, the light in it what it did itself.
  import { data, Doing, go, num, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, live, type Topic } from "../api.ts";
  import Notices from "../Notices.svelte";
  import Papers from "../Papers.svelte";
  import Reading from "../Reading.svelte";
  import { stays } from "../stays.svelte.ts";
  import Try from "../Try.svelte";

  const topics = stays(() => "topics", data(() => api.listTopics(), live));
  const all = $derived(topics.value?.topics ?? []);
  const top = $derived(Math.max(1, ...all.map((x) => x.asked)));
  const alone = $derived(all.filter((x) => x.alone).length);
  /** Enough went out unchanged: it asks whether it may take this on. */
  const asks = (x: Topic) => x.released && !!x.tell && !x.alone && x.inARow >= x.needed;
  const groups = $derived(
    [
      // What it wrote down itself first, the newest on top: as many as Today says. Then what it may take on.
      { key: "yes", title: t("Hier fehlt dein Ja", "Your yes is missing here"), says: "", list: all.filter((x) => !x.released && x.tell).sort((a, b) => b.changedAt.localeCompare(a.changedAt)) },
      { key: "may", title: t("Darf ich das allein?", "May I do this alone?"), says: "", list: all.filter(asks) },
      { key: "empty", title: t("Hier fehlt noch, was gilt", "What holds is missing here"), says: t("Danach wird gefragt, und ich weiß noch nichts dazu. Ein Satz von dir genügt.", "People ask about it, and I know nothing yet. One sentence from you is enough."), list: all.filter((x) => !x.tell) },
      { key: "alone", title: t("Das mache ich allein", "I do this by myself"), says: "", list: all.filter((x) => x.released && x.tell && x.alone) },
      { key: "shown", title: t("Hier zeige ich dir jede Antwort vorher", "Here I show you each answer first"), says: t("Gehen genug davon hintereinander unverändert raus, frage ich dich, ob ich das Thema übernehmen darf.", "Once enough of them in a row leave unchanged, I ask you whether I may take the topic on."), list: all.filter((x) => x.released && x.tell && !x.alone && !asks(x)) },
    ].filter((g) => g.list.length),
  );
  const part = $derived.by(() => {
    const me = all.reduce((n, x) => n + x.byAgent, 0), us = all.reduce((n, x) => n + x.byUs, 0);
    return me + us ? Math.round((100 * me) / (me + us)) : 0;
  });
  const share = (x: Topic) => (x.byAgent + x.byUs ? (100 * x.byAgent) / (x.byAgent + x.byUs) : 0);
  let giving = $state(false), adding = $state(false), title = $state(""), tell = $state("");
  const doing = new Doing();
  const add = () =>
    doing.do(async () => {
      const x = await api.changeTopic({ title: title.trim(), tell: tell.trim(), released: !!tell.trim() || undefined });
      adding = false;
      title = tell = "";
      go(`/topics/${x.id}`);
    }, true);
</script>

{#snippet teach()}<button class="b l" onclick={() => (giving = true)}><Icon name="clip" size={14} />{t("Aus einer Datei", "From a file")}</button><button class="b l" onclick={() => (adding = true)}><Icon name="plus" size={14} />{t("Neues Thema", "New topic")}</button>{/snippet}

<div class="page">
  <header class="head side">
    <div class="says">
      <h1 class="headline long">{!topics.value ? t("Themen", "Topics") : !all.length ? t("Noch weiß ich nicht, was Kunden fragen.", "I do not know yet what customers ask.") : alone ? t(`${alone === 1 ? "Eins" : num(alone)} von ${num(all.length)} Themen beantworte ich allein.`, `I answer ${num(alone)} of ${num(all.length)} topics by myself.`) : t("Noch zeige ich dir jede Antwort vorher.", "So far I show you every answer first.")}</h1>
      {#if part}<p class="lead">{t(`Das waren ${part} % aller Antworten in den letzten 90 Tagen.`, `That was ${part}% of all answers in the last 90 days.`)}</p>{/if}
    </div>
    <div class="acts wide">{@render teach()}</div>
  </header>
  <Reading />
  {#if topics.fault && !topics.value}<section class="card"><Fault fault={topics.fault} again={topics.again} /></section>
  {:else if !topics.value}<div class="wait" style:height="420px"></div>
  {:else if !all.length}
    <section class="card"><Empty mood="listen" title={t("Themen entstehen von selbst.", "Topics come up by themselves.")} text={t("Ich lerne sie aus euren alten Antworten, eurer Website, aus Dateien und dem, was ihr mir sagt.", "I learn them from your old answers, your website, files and what you tell me.")}><button class="b p l" onclick={() => (giving = true)}>{t("Aus einer Datei lernen", "Learn from a file")}</button><a class="b l" href="/settings">{t("Website lesen lassen", "Have me read the website")}</a></Empty></section>
  {:else}
    <div class="both">
      <div class="stack" data-walk="rows">
        <p class="key small t2"><span><i class="me"></i>{t("Allein beantwortet", "Answered alone")}</span><span><i class="us"></i>{t("Mit euch", "With you")}</span><span class="mute">{t("Anfragen der letzten 90 Tage", "Requests of the last 90 days")}</span></p>
        {#each groups as g (g.key)}
          <section class="card" class:ready={["yes", "may", "empty"].includes(g.key)}>
            <h2 class="ct">{g.title}<span class="end">{num(g.list.length)}</span></h2>
            {#if g.says}<p class="small t2 how">{g.says}</p>{/if}
            <ul class="rows">
              {#each g.list as x, i (x.id)}
                <li>
                  <a class="row" href="/topics/{x.id}" data-row>
                    <span class="name"><b class="cut">{x.title}</b><small class="cut mute">{x.covers}</small></span>
                    <span class="track" role="img" aria-label={t(`${x.asked} Anfragen, ${Math.round(share(x))} % allein beantwortet`, `${x.asked} requests, ${Math.round(share(x))}% answered alone`)}><span class="room"><span class="bar" style:width="{Math.max(3, (x.asked / top) * 100)}%" style:--i={i}><i style:width="{share(x)}%"></i></span></span><span class="n small">{num(x.asked)}</span></span>
                    <span class="state small">
                      {#if !x.tell}<span class="tag hot">{t("Was gilt?", "What holds?")}</span>
                      {:else if !x.released}<span class="tag hot">{t("Stimmt das noch?", "Still right?")}</span>
                      {:else if asks(x)}<span class="tag may"><Icon name="ai" size={14} />{t("Darf ich das allein?", "May I do this alone?")}</span>
                      {:else if x.alone}<span class="mute">{x.byAgent ? t(`${num(x.byAgent)} davon allein`, `${num(x.byAgent)} of them alone`) : t("ab jetzt allein", "alone from now on")}</span>
                      {:else}<span class="t2">{t(`noch ${num(x.needed - x.inARow)}, dann frage ich dich`, `${num(x.needed - x.inARow)} more, then I ask you`)}</span>{/if}
                    </span>
                  </a>
                </li>
              {/each}
            </ul>
          </section>
        {/each}
        <div class="acts slim">{@render teach()}</div>
      </div>
      <div class="tools"><Try /><Notices /></div>
    </div>
  {/if}
</div>

{#if giving}
  <Sheet title={t("Woraus soll ich lernen?", "What shall I learn from?")} onclose={() => (giving = false)}><Papers list done={() => (giving = false)} /></Sheet>
{/if}
{#if adding}
  <Sheet title={t("Was soll ich wissen?", "What should I know?")} onclose={() => (adding = false)}>
    <form id="topic" class="form" onsubmit={(e) => (e.preventDefault(), void add())}>
      <label class="field"><span>{t("Wonach fragen Kunden?", "What do customers ask about?")}</span><!-- svelte-ignore a11y_autofocus --><input autofocus bind:value={title} placeholder={t("Gutscheine", "Vouchers")} /></label>
      <label class="field"><span>{t("Was darf ich ihnen sagen?", "What may I tell them?")}</span><textarea bind:value={tell} placeholder={t("Gutscheine gibt es im Laden und per Mail, ab 10 Euro. Sie gelten drei Jahre.", "Vouchers are sold in the shop and by mail, from 10 euros. They are valid for three years.")}></textarea></label>
      <p class="small t2">{t("Schreib einfach auf, was stimmt. Den Ton treffe ich selbst.", "Just write down what is true. I find the tone myself.")}</p>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </form>
    {#snippet foot()}<button class="b p l" form="topic" disabled={!title.trim() || doing.now}>{t("Merken", "Keep it")}</button><button class="b l" onclick={() => (adding = false)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .side {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 16px 24px;
  }
  .says {
    display: grid;
    flex: 1 1 24rem;
    gap: var(--s2);
  }
  .both,
  .tools {
    display: grid;
    gap: var(--s3);
    align-items: start;
  }
  .tools {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr));
  }
  .slim {
    display: none;
  }
  @media (min-width: 1280px) {
    .both {
      grid-template-columns: minmax(0, 1fr) 304px;
    }
    .tools {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .stack {
    container: list / inline-size;
  }
  .how {
    max-width: 68ch;
    margin: -8px 0 10px;
    line-height: 1.45;
  }
  .row {
    min-height: 60px;
    gap: 20px;
  }
  .name {
    flex: 1 1 0;
    min-width: 0;
  }
  .name b {
    display: block;
    font-weight: 600;
  }
  .name small {
    display: block;
    font-size: var(--t-cap);
  }
  .track {
    display: flex;
    align-items: center;
    gap: 10px;
    flex: 0 1 34%;
    min-width: 0;
  }
  .room {
    flex: 1;
    min-width: 0;
  }
  .bar {
    display: block;
    height: 12px;
    border-radius: 6px;
    background: color-mix(in oklch, var(--ink) 22%, transparent);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--vizg, var(--grad));
  }
  .n {
    flex: none;
    min-width: 3ch;
    font-variant-numeric: tabular-nums;
    text-align: right;
  }
  .state {
    display: flex;
    justify-content: flex-end;
    flex: 0 0 188px;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  /* The question it may ask only seldom, and the one worth most. */
  .may {
    height: 32px;
    padding: 0 14px;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
  }
  .hot {
    background: color-mix(in oklch, var(--warn) 16%, transparent);
    color: var(--warn-ink);
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    padding: 6px var(--s5);
  }
  .key span {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .key i {
    width: 10px;
    height: 10px;
    border-radius: 3px;
  }
  .me {
    background: var(--vizg, var(--grad));
  }
  .us {
    background: color-mix(in oklch, var(--ink) 22%, transparent);
  }
  .form {
    display: grid;
    gap: 16px;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .bar {
      animation: grow 0.7s var(--ease) backwards;
      animation-delay: calc(var(--i) * 30ms);
    }
  }
  @keyframes grow {
    from {
      width: 0;
    }
  }
  @container list (max-width: 600px) {
    .row {
      flex-wrap: wrap;
      gap: 8px 14px;
      padding-block: 12px;
    }
    .name {
      flex: 1 1 100%;
    }
    .state {
      flex: 0 0 172px;
    }
    .track {
      flex: 1 1 0;
    }
  }
  @media (max-width: 720px) {
    .wide {
      display: none;
    }
    .slim {
      display: flex;
    }
    .slim :global(.b) {
      flex: 1;
    }
    .key {
      padding-inline: var(--s4);
    }
  }
</style>

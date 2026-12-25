<script lang="ts">
  // What customers ask, by how often, and how much of it the agent answers
  // alone: the length is how many asked, the light in it what it did itself.
  import { at, data, Doing, go, num, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, live, type Topic } from "../api.ts";
  import Notices from "../Notices.svelte";
  import Papers from "../Papers.svelte";
  import Reading from "../Reading.svelte";
  import Try from "../Try.svelte";

  const topics = data(() => api.listTopics(), live);
  const all = $derived(topics.value?.topics ?? []);
  const only = $derived(at.query.get("show") === "drafts");
  const shown = $derived(only ? all.filter((x) => !x.released).sort((a, b) => b.changedAt.localeCompare(a.changedAt)) : all); // what is new stands first
  const top = $derived(Math.max(1, ...all.map((x) => x.asked)));
  const alone = $derived(all.filter((x) => x.alone).length);
  const drafts = $derived(all.filter((x) => !x.released).length);
  const part = $derived.by(() => {
    const me = all.reduce((n, x) => n + x.byAgent, 0), us = all.reduce((n, x) => n + x.byUs, 0);
    return me + us ? Math.round((100 * me) / (me + us)) : 0;
  });
  const share = (x: Topic) => (x.byAgent + x.byUs ? (100 * x.byAgent) / (x.byAgent + x.byUs) : 0);
  let giving = $state(false), adding = $state(false), title = $state(""), tell = $state("");
  const doing = new Doing();
  const add = () =>
    doing.do(async () => {
      const x = await api.changeTopic({ title: title.trim(), tell: tell.trim(), released: true });
      adding = false;
      title = tell = "";
      go(`/topics/${x.id}`);
    }, true);
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">{!topics.value ? t("Themen", "Topics") : !all.length ? t("Noch weiß ich nicht, was Kunden fragen.", "I do not know yet what customers ask.") : alone ? t(`${alone === 1 ? "Ein Thema" : `${num(alone)} Themen`} von ${num(all.length)} beantworte ich allein.`, `I answer ${num(alone)} of ${num(all.length)} topics by myself.`) : t("Noch frage ich dich bei jedem Thema.", "So far I ask you on every topic.")}</h1>
    {#if all.length}<p class="lead">{part ? t(`Das waren ${part} % aller Antworten in den letzten 90 Tagen. Ein Thema übernehme ich erst, wenn du ja sagst.`, `That was ${part}% of all answers in the last 90 days. I take on a topic only when you say yes.`) : t("Wenn ich bei einem Thema ein paarmal hintereinander richtig lag, frage ich, ob ich es übernehmen darf.", "Once I was right on a topic a few times in a row, I ask whether I may take it on.")}</p>{/if}
  </header>
  <div class="acts tools">
    {#if drafts}<div class="seg" role="radiogroup" aria-label={t("Was gezeigt wird", "What is shown")}><button role="radio" aria-checked={!only} onclick={() => go("/topics")}>{t("Alle", "All")}</button><button role="radio" aria-checked={only} onclick={() => go("/topics?show=drafts")}>{t(`Zu bestätigen (${drafts})`, `To confirm (${drafts})`)}</button></div>{/if}
    <button class="b l add" onclick={() => (giving = true)}><Icon name="clip" size={14} />{t("Aus einer Datei", "From a file")}</button><button class="b l" onclick={() => (adding = true)}><Icon name="plus" size={14} />{t("Neues Thema", "New topic")}</button>
  </div>
  <Reading />
  {#if topics.fault && !topics.value}<section class="card"><Fault fault={topics.fault} again={topics.again} /></section>
  {:else if !topics.value}<div class="wait" style:height="420px"></div>
  {:else if !shown.length}
    <section class="card">{#if only}<Empty mood="happy" title={t("Alles ist bestätigt.", "Everything is confirmed.")} />{:else}<Empty mood="listen" title={t("Themen entstehen von selbst.", "Topics come up by themselves.")} text={t("Ich lerne sie aus euren alten Antworten, eurer Website, aus Dateien und dem, was ihr mir sagt.", "I learn them from your old answers, your website, files and what you tell me.")}><button class="b p l" onclick={() => (giving = true)}>{t("Aus einer Datei lernen", "Learn from a file")}</button><a class="b l" href="/settings">{t("Website lesen lassen", "Have me read the website")}</a></Empty>{/if}</section>
  {:else}
    {#if !only}<div class="grid2"><Try /><Notices /></div>{/if}
    <section class="card">
      <ul class="rows">
        {#each shown as x, i (x.id)}
          <li>
            <a class="row" href="/topics/{x.id}">
              <span class="name"><b class="cut">{x.title}</b><small class="cut mute">{x.covers}</small></span>
              <span class="track" aria-label={t(`${x.asked} Anfragen, ${Math.round(share(x))} % allein beantwortet`, `${x.asked} requests, ${Math.round(share(x))}% answered alone`)}><span class="bar" style:width="{Math.max(3, (x.asked / top) * 100)}%" style:--i={i}><i style:width="{share(x)}%"></i></span><span class="n small">{num(x.asked)}</span></span>
              <span class="state small">
                {#if !x.released}<span class="tag hot">{t("Stimmt das noch?", "Still right?")}</span>
                {:else if x.alone}<span class="tag on"><Icon name="ai" size={12} />{t("Allein", "Alone")}</span>
                {:else if x.inARow > 0}<span class="steps" title={t(`${x.inARow} von ${x.needed} Antworten hintereinander gingen unverändert raus`, `${x.inARow} of ${x.needed} answers in a row went out unchanged`)}>{#each { length: x.needed } as _, k (k)}<i class:hit={k < x.inARow}></i>{/each}</span><span class="t2">{t(`${Math.min(x.inARow, x.needed)} von ${x.needed} richtig`, `${Math.min(x.inARow, x.needed)} of ${x.needed} right`)}</span>
                {:else}<span class="t2">{t("Frage dich", "Asks you")}</span>{/if}
              </span>
            </a>
          </li>
        {/each}
      </ul>
      <p class="key small t2"><span><i class="me"></i>{t("Allein beantwortet", "Answered alone")}</span><span><i class="us"></i>{t("Mit euch", "With you")}</span><span class="mute">{t("Letzte 90 Tage", "Last 90 days")}</span></p>
    </section>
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
  .tools .add {
    margin-left: auto;
  }
  @media (max-width: 720px) {
    .tools .seg {
      flex-basis: 100%;
    }
    .tools .seg button,
    .tools .b {
      flex: 1;
    }
    .tools .add {
      margin-left: 0;
    }
  }
  .row {
    min-height: 64px;
    gap: 20px;
  }
  .name {
    flex: 0 1 300px;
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
    flex: 1;
    min-width: 0;
  }
  .bar {
    display: block;
    height: 14px;
    border-radius: 7px;
    background: color-mix(in oklch, var(--ink) 22%, transparent);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--vizg, var(--grad));
  }
  .n {
    font-variant-numeric: tabular-nums;
  }
  .state {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 10px;
    flex: 0 0 190px;
  }
  .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .hot {
    background: color-mix(in oklch, var(--warn) 16%, transparent);
    color: var(--warn-ink);
  }
  .steps {
    display: inline-flex;
    gap: 3px;
  }
  .steps i {
    width: 5px;
    height: 14px;
    border-radius: 3px;
    background: var(--field);
  }
  .steps .hit {
    background: var(--ok);
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin-top: 16px;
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
  @media (max-width: 820px) {
    .row {
      flex-wrap: wrap;
      gap: 8px 14px;
      padding-block: 12px;
    }
    .name {
      flex: 1 1 60%;
    }
    .state {
      flex: 0 0 auto;
    }
    .steps {
      display: none;
    }
    .track {
      flex: 1 1 100%;
      order: 3;
    }
  }
</style>

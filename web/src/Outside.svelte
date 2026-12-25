<script lang="ts">
  // A mail to someone outside who may know, and what the customer hears at the
  // same time. Whoever says yes reads both, and can change either.
  import { asFault, Doing, first, here, t, upload } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { api } from "./api.ts";
  import Goes from "./Goes.svelte";

  type Ask = { request?: number; to?: string; name?: string; subject?: string; text?: string; files?: number[]; meanwhile?: string; meanwhileOurs?: string };
  let { input, change, done = false, customer = "" }: { input: Ask; change: (x: Partial<Ask>) => void; done?: boolean; /** Who asked us; looked up when left out. */ customer?: string } = $props();
  let who = $state(untrack(() => customer)), files = $state<{ id: number; name: string; mime?: string }[]>([]);
  // What the customer was to hear stays while it is switched off.
  const word = untrack(() => ({ meanwhile: input.meanwhile ?? "", meanwhileOurs: input.meanwhileOurs }));
  let kept = $state(word.meanwhile);
  untrack(() => {
    if (!input.request || (who && !input.files?.length)) return;
    void api.getRequest({ request: input.request }).then(
      (w) => {
        who ||= w.request.name;
        files = w.messages.flatMap((m) => m.files ?? []).filter((f) => input.files?.includes(f.id));
      },
      () => {},
    );
  });
  const put = new Doing();
  let picker = $state<HTMLInputElement>();
  const attach = (l: FileList | null) => {
    const all = [...(l ?? [])];
    if (all.length) void put.do(async () => { for (const f of all) files.push(await upload(f)); change({ files: files.map((f) => f.id) }); }, true);
  };
  const say = (text: string) => ((kept = text || kept), change({ meanwhile: text, meanwhileOurs: text === word.meanwhile ? word.meanwhileOurs : undefined }));
  const me = $derived(here.me);
</script>

<div class="l">
  <dl>
    <div><dt>{t("An", "To")}</dt><dd>{#if done}{input.name ? `${input.name}, ` : ""}{input.to}{:else}<input type="email" autocomplete="off" value={input.to ?? ""} placeholder={t("name@beispiel.de", "name@example.com")} aria-label={t("Mailadresse, an die die Frage geht", "Mail address the question goes to")} oninput={(e) => change({ to: e.currentTarget.value.trim() })} />{/if}</dd></div>
    <div><dt>{t("Betreff", "Subject")}</dt><dd>{#if done}{input.subject}{:else}<input autocomplete="off" value={input.subject ?? ""} placeholder={t("Worum geht es?", "What is it about?")} aria-label={t("Betreff", "Subject")} oninput={(e) => change({ subject: e.currentTarget.value })} />{/if}</dd></div>
  </dl>
  {#if done}<p class="paper">{input.text}</p>
  {:else}<textarea class="paper" value={input.text ?? ""} rows="3" aria-label={t("Die Frage", "The question")} placeholder={t("Was wollen wir wissen?", "What do we want to know?")} oninput={(e) => change({ text: e.currentTarget.value })}></textarea>{/if}
  <p class="end">{[t("Viele Grüße", "Kind regards"), me?.person.name, me?.company].filter(Boolean).join(", ")}</p>
  <Goes {files} drop={done ? undefined : (i) => (files.splice(i, 1), change({ files: files.map((f) => f.id) }))} />
  {#if !done}<div class="tools"><span class="small">{t(`${first(who || t("Der Kunde", "The customer"))} sieht davon nichts.`, `${first(who || "The customer")} sees none of this.`)}</span><button type="button" class="b sm" disabled={put.now} onclick={() => picker?.click()}><Icon name="clip" size={14} />{t("Anhängen", "Attach")}</button><input type="file" multiple hidden bind:this={picker} onchange={(e) => (attach(e.currentTarget.files), (e.currentTarget.value = ""))} /></div>{/if}
</div>
{#if put.fault}<Fault fault={asFault(put.fault)} small />{/if}
{#if kept}
  <div class="l word">
    <div class="tools"><span id="word-{input.request}">{t(`${first(who)} gleich Bescheid geben`, `Tell ${first(who)} right away`)}</span>{#if !done}<button type="button" class="sw" role="switch" aria-checked={!!input.meanwhile} aria-labelledby="word-{input.request}" onclick={() => say(input.meanwhile ? "" : kept)}></button>{/if}</div>
    {#if input.meanwhile}
      {#if done}<p class="paper">{input.meanwhile}</p>{:else}<textarea class="paper" value={input.meanwhile} rows="2" aria-label={t(`Was ${first(who)} hört`, `What ${first(who)} hears`)} oninput={(e) => say(e.currentTarget.value)}></textarea>{/if}
      {#if input.meanwhileOurs}<p class="end">{input.meanwhileOurs}</p>{/if}
    {/if}
  </div>
{/if}

<style>
  .l {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    border-radius: var(--r-md);
    background: var(--field);
  }
  dl {
    padding: 6px 18px;
    border-bottom: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  dl div {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 32px;
  }
  dt {
    flex: none;
    width: 52px;
    color: var(--mute);
  }
  dd {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  dd input {
    width: 100%;
    min-height: 32px;
    padding: 0;
    border: 0;
    border-radius: 4px;
    background: none;
    font-size: inherit;
    text-overflow: ellipsis;
  }
  .paper {
    padding: 16px 18px;
    font-size: var(--t-lead);
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  textarea.paper {
    min-height: 0;
    border: 0;
    background: none;
    resize: none;
    field-sizing: content;
  }
  .end {
    padding: 0 18px 14px;
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.5;
    white-space: pre-line;
  }
  .tools {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    min-height: 48px;
    padding: 8px 10px 8px 18px;
    border-top: 1px solid var(--hl);
    color: var(--t2);
  }
  .word .tools {
    padding-right: 18px;
    border-top: 0;
    font-weight: 500;
  }
  .word .paper {
    padding-top: 2px;
    font-size: inherit;
  }
  @media (max-width: 720px) {
    dl,
    .paper {
      padding-inline: 14px;
    }
    .end,
    .tools {
      padding-left: 14px;
    }
  }
</style>

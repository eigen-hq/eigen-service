<script lang="ts">
  // Everyone who asked. Who waits stands on one line of time, so one sees at
  // a glance whether anyone waits too long.
  import { at, data, Doing, go, num, shortDay, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, keyOf, live, needs, since, type Decision, type Request } from "../api.ts";

  let { decisions }: { decisions: Decision[] } = $props();

  type Show = "us" | "them" | "done" | "aside";
  const show = $derived((at.query.get("show") as Show) || "us");
  const names: [Show, string][] = [["us", t("Wartet auf uns", "Waits for us")], ["them", t("Wartet auf Kunden", "Waits for them")], ["done", t("Erledigt", "Done")], ["aside", t("Beiseite", "Set aside")]];
  const short = { us: t("Bei uns", "With us"), them: t("Bei Kunden", "With them"), done: t("Erledigt", "Done"), aside: t("Beiseite", "Set aside") };
  let text = $state("");
  let limit = $state(50);
  const read = () =>
    text.trim().length > 1
      ? api.findRequests({ text: text.trim(), limit })
      : show === "us"
        ? api.findRequests({ waits: true, limit: 200 })
        : api.findRequests({ state: show === "them" ? "waiting" : show, limit });
  const list = data(read, live);
  const all = $derived(list.value?.requests ?? []);
  const waits = $derived(text.trim().length > 1 ? [] : show === "us" ? all : []);

  // What needs a word from a person says which one. And who writes because of
  // the same thing waits for one answer, so they stand as one.
  const asks = $derived(new Map(decisions.flatMap((d) => (d.request ? [[d.request.id, d] as const] : []))));
  type Item = { key: string; r: Request; crowd?: Decision; more: Request[] };
  const items = $derived.by(() => {
    const crowds = new Map(waits.length ? decisions.flatMap((d) => ((d.same?.length ?? 0) > 1 ? d.same!.map((r) => [r.id, d] as const) : [])) : []);
    const out: Item[] = [], of = new Map<Decision, Item>();
    for (const r of all) {
      const crowd = asks.has(r.id) ? undefined : crowds.get(r.id), one = crowd && of.get(crowd);
      if (one) one.more.push(r);
      else {
        const item: Item = { key: crowd ? keyOf(crowd) : `r${r.id}`, r, crowd, more: [r] };
        if (crowd) of.set(crowd, item);
        out.push(item);
      }
    }
    return out.map((i) => (i.crowd && i.more.length < 2 ? { ...i, crowd: undefined } : i));
  });
  let open = $state<string[]>([]);

  // The line of time: an hour, a day and a week each get their share.
  const stops = [0, 60, 360, 1440, 4320, 10080], marks = [t("jetzt", "now"), t("1 Std.", "1 h"), t("6 Std.", "6 h"), t("1 Tag", "1 day"), t("3 Tage", "3 days"), t("1 Woche", "1 week")];
  const top = $derived(Math.max(3, stops.findIndex((s) => s * 60000 >= Math.max(0, ...waits.map((r) => Date.now() - +new Date(r.waitsSince!)))) || 3));
  const end = $derived(top < 0 ? stops.length - 1 : top);
  const x = (r: Request) => {
    const m = Math.min(stops[end]!, (Date.now() - +new Date(r.waitsSince!)) / 60000), i = Math.max(1, stops.findIndex((s) => s >= m));
    return ((i - 1 + (m - stops[i - 1]!) / (stops[i]! - stops[i - 1]!)) / end) * 100;
  };
  let wide = $state(800);
  const dots = $derived.by(() => {
    const near = 40 / Math.max(200, wide) * 100, rows: number[] = [];
    return (waits.length ? items : [])
      .map((i) => ({ i, r: i.r, x: x(i.r) }))
      .sort((a, b) => a.x - b.x)
      .map((d) => {
        let row = rows.findIndex((last) => d.x - last >= near);
        if (row < 0) row = rows.length;
        rows[row] = d.x;
        return { ...d, row };
      });
  });
  const height = $derived((Math.max(0, ...dots.map((d) => d.row)) + 1) * 40);

  const headline = $derived.by(() => {
    if (text.trim().length > 1) return all.length === 1 ? t("Eine Anfrage passt.", "One request fits.") : t(`${num(all.length)} Anfragen passen.`, `${num(all.length)} requests fit.`);
    if (show === "us") return !all.length ? t("Niemand wartet auf uns.", "Nobody waits for us.") : all.length === 1 ? t("Ein Mensch wartet auf uns.", "One person waits for us.") : t(`${num(all.length)} Menschen warten auf uns.`, `${num(all.length)} people wait for us.`);
    return show === "them" ? t("Hier sind die Kunden am Zug.", "Here it is the customers' turn.") : show === "done" ? t("Das ist erledigt.", "This is done.") : t("Das waren keine Anfragen.", "These were no requests.");
  });
  const who = (r: Request) => (r.state === "working" ? t("Ich schreibe gerade", "I am writing") : r.state === "you" ? (r.ownerName ? t(`Liegt bei ${r.ownerName}`, `${r.ownerName} has it`) : asks.has(r.id) ? needs(asks.get(r.id)!) : t("Braucht dich", "Needs you")) : r.state === "waiting" ? (r.dueAt ? t(`Kommt ${shortDay(r.dueAt)} wieder`, `Comes back ${shortDay(r.dueAt)}`) : t("Beantwortet", "Answered")) : r.state === "done" ? (r.happy > 0 ? t("Hat geholfen", "Helped") : t("Erledigt", "Done")) : r.why || t("Beiseite", "Set aside"));

  let calling = $state(false);
  let call = $state({ text: "", name: "", email: "", phone: "" });
  const doing = new Doing();
  const note = () =>
    doing.do(async () => {
      const r = await api.createRequest({ ...call, channel: "phone" });
      calling = false;
      call = { text: "", name: "", email: "", phone: "" };
      tell(t("Notiert. Ich schreibe eine Antwort.", "Noted. I am writing an answer."));
      go(`/requests/${r.id}`);
    }, true);
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">{list.value || list.fault ? headline : t("Anfragen", "Requests")}</h1>
  </header>
  <div class="bar">
    <div class="seg" role="radiogroup" aria-label={t("Was gezeigt wird", "What is shown")}>{#each names as [k, l] (k)}<button role="radio" aria-checked={show === k && text.trim().length < 2} onclick={() => ((text = ""), (limit = 50), go(k === "us" ? "/requests" : `/requests?show=${k}`))}><span class="far">{l}</span><span class="near">{short[k]}</span></button>{/each}</div>
    <label class="search"><Icon name="search" size={16} /><input class="in" type="search" bind:value={text} placeholder={t("Name, Adresse oder Worte", "Name, address or words")} aria-label={t("Anfragen suchen", "Search requests")} /></label>
    <button class="b l" onclick={() => (calling = true)}><Icon name="phone" size={14} />{t("Anruf notieren", "Note a call")}</button>
  </div>

  {#if waits.length > 1}
    <section class="card line" aria-label={t("Wie lange sie warten", "How long they wait")}>
      <div class="dots" bind:clientWidth={wide} style:height="{height}px">
        {#each dots as d (d.i.key)}
          {#if d.i.crowd}<a href="/?card={d.i.key}" class="hot crowd" style:left="{d.x}%" style:bottom="{d.row * 40}px" title="{d.i.crowd.card.title}, {since(d.r.waitsSince!)}">{d.i.more.length}</a>
          {:else}<a href="/requests/{d.r.id}" class:hot={d.r.urgent > 0} style:left="{d.x}%" style:bottom="{d.row * 40}px" title="{d.r.name}, {since(d.r.waitsSince!)}: {d.r.gist}"><Avatar name={d.r.name} size={34} /></a>{/if}
        {/each}
      </div>
      <ol class="axis" aria-hidden="true">{#each marks.slice(0, end + 1) as m, i (i)}<li style:left="{(i / end) * 100}%">{m}</li>{/each}</ol>
    </section>
  {/if}

  {#if list.fault && !list.value}<section class="card"><Fault fault={list.fault} again={list.again} /></section>
  {:else if !list.value}<div class="wait" style:height="320px"></div>
  {:else if !all.length}
    <section class="card">
      {#if text.trim().length > 1}<Empty mood="think" title={t("Dazu finde ich nichts.", "I find nothing for this.")} text={t("Versuch es mit einem Namen, einer Adresse oder einem anderen Wort.", "Try a name, an address or another word.")} />
      {:else if show === "us"}<Empty mood="happy" title={t("Alle haben eine Antwort.", "Everyone has an answer.")} text={t("Neue Anfragen erscheinen hier von selbst.", "New requests appear here by themselves.")} />
      {:else}<Empty title={t("Hier ist noch nichts.", "Nothing here yet.")} />{/if}
    </section>
  {:else}
    <section class="card">
      <ul class="rows">
        {#snippet row(r: Request)}
          <a class="row" href="/requests/{r.id}">
            <Avatar name={r.name} size={36} />
            <span class="mid"><span class="cut b1">{r.gist || r.subject || t("Neue Anfrage", "New request")}</span><small class="cut">{r.name}{#if r.topicTitle}, {r.topicTitle}{/if}</small>{#if r.urgent && r.state !== "done"}<small class="near warn">{r.urgentWhy || t("Eilt", "Urgent")}</small>{/if}</span>
            {#if r.urgent && r.state !== "done"}<span class="tag hot2 cut">{r.urgentWhy || t("Eilt", "Urgent")}</span>{/if}
            <span class="who small t2 cut">{who(r)}</span>
            <span class="when small mute">{since(r.waitsSince || r.lastAt)}</span>
          </a>
        {/snippet}
        {#each items as i (i.key)}
          <li>
            {#if i.crowd}
              {@const on = open.includes(i.key)}
              <div class="row many">
                <span class="crowd">{i.more.length}</span>
                <a class="mid" href="/?card={i.key}"><span class="cut b1">{i.crowd.card.title}</span><small class="cut">{t(`${i.more[0]!.name}, ${i.more[1]!.name}${i.more.length > 2 ? ` und ${num(i.more.length - 2)} mehr` : ""}. Eine Antwort für alle.`, `${i.more[0]!.name}, ${i.more[1]!.name}${i.more.length > 2 ? ` and ${num(i.more.length - 2)} more` : ""}. One answer for all.`)}</small></a>
                <button class="b sm" aria-expanded={on} onclick={() => (open = on ? open.filter((k) => k !== i.key) : [...open, i.key])} aria-label={on ? t("Zuklappen", "Close") : t("Einzeln zeigen", "Show one by one")}><span class="far">{on ? t("Zuklappen", "Close") : t("Einzeln", "One by one")}</span><span class="fold" class:on><Icon name="caret" size={14} /></span></button>
                <span class="when small mute">{since(i.r.waitsSince || i.r.lastAt)}</span>
              </div>
              {#if on}<ul class="in-it">{#each i.more as r (r.id)}<li>{@render row(r)}</li>{/each}</ul>{/if}
            {:else}{@render row(i.r)}{/if}
          </li>
        {/each}
      </ul>
      {#if all.length >= limit && show !== "us"}<button class="b l more" onclick={() => ((limit += 50), void list.again())}>{t("Ältere zeigen", "Show older")}</button>{/if}
    </section>
  {/if}
</div>

{#if calling}
  <Sheet title={t("Wer hat angerufen?", "Who called?")} onclose={() => (calling = false)}>
    <form id="call" class="form" onsubmit={(e) => (e.preventDefault(), void note())}>
      <label class="field"><span>{t("Worum geht es?", "What is it about?")}</span><!-- svelte-ignore a11y_autofocus --><textarea autofocus bind:value={call.text} placeholder={t("Braucht ihr Rad bis Freitag zurück und fragt, was die Reparatur kostet", "Needs her bike back by Friday and asks what the repair costs")}></textarea></label>
      <label class="field"><span>{t("Name", "Name")}</span><input bind:value={call.name} autocomplete="off" /></label>
      <div class="two">
        <label class="field"><span>{t("E-Mail, dann schreibe ich die Antwort", "Email, then I write the answer")}</span><input type="email" bind:value={call.email} autocomplete="off" /></label>
        <label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={call.phone} autocomplete="off" /></label>
      </div>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </form>
    {#snippet foot()}<button class="b p l" form="call" disabled={!call.text.trim() || doing.now}>{t("Notieren", "Note it")}</button><button class="b l" onclick={() => (calling = false)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-bottom: 4px;
  }
  .search {
    position: relative;
    flex: 1 1 220px;
    max-width: 380px;
    margin-left: auto;
  }
  .search :global(svg) {
    position: absolute;
    top: 50%;
    left: 14px;
    color: var(--mute);
    transform: translateY(-50%);
  }
  .search .in {
    padding-left: 40px;
    border-radius: var(--r-pill);
  }
  .line {
    padding: var(--s5) var(--s6) 44px;
  }
  .dots {
    position: relative;
  }
  .dots a {
    position: absolute;
    transform: translateX(-50%);
    border-radius: 50%;
    transition: transform var(--d2) var(--ease);
  }
  .dots a:is(:hover, :focus-visible) {
    z-index: 2;
    transform: translateX(-50%) scale(1.15);
  }
  .dots .hot {
    box-shadow: 0 0 0 2px var(--bg-page), 0 0 0 4px var(--warn);
  }
  .axis {
    position: relative;
    height: 1px;
    margin-top: 10px;
    background: linear-gradient(90deg, var(--ok), var(--hl3) 30%, var(--warn));
  }
  .axis li {
    position: absolute;
    top: 9px;
    transform: translateX(-50%);
    color: var(--mute);
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  .axis li:first-child {
    transform: none;
  }
  .axis li:last-child {
    transform: translateX(-100%);
  }
  .crowd {
    display: grid;
    flex: none;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .dots .crowd {
    width: 34px;
    height: 34px;
    text-decoration: none;
  }
  .many .mid {
    color: inherit;
    text-decoration: none;
  }
  .fold {
    display: grid;
    transition: transform var(--d2) var(--ease);
  }
  .fold.on {
    transform: rotate(180deg);
  }
  .in-it {
    margin-left: 48px;
    border-left: 1px solid var(--hl);
  }
  .near {
    display: none;
  }
  .b1 {
    display: block;
    font-weight: 500;
  }
  small {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .hot2 {
    max-width: 220px;
    overflow: hidden;
    background: color-mix(in oklch, var(--warn) 16%, transparent);
    color: var(--warn-ink);
  }
  .who {
    flex: 0 1 200px;
    text-align: right;
  }
  .when {
    flex: 0 0 72px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .more {
    margin-top: 12px;
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
    gap: 16px;
    align-items: end;
  }
  @media (max-width: 720px) {
    .search {
      flex-basis: 100%;
      max-width: none;
      order: 3;
    }
    .who,
    .hot2,
    .far {
      display: none;
    }
    .near {
      display: block;
    }
    .warn {
      color: var(--warn-ink);
    }
    .many .b {
      order: 1;
      width: 32px;
      height: 32px;
      padding: 0;
      justify-content: center;
    }
    .seg {
      flex: 1 1 100%;
    }
    .seg > button {
      flex: 1;
      padding: 0 6px;
    }
    .b1.cut {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 3;
      line-clamp: 3;
      line-height: 1.35;
      white-space: normal;
    }
    .when {
      flex-basis: auto;
      align-self: flex-start;
      padding-top: 2px;
    }
    .in-it {
      margin-left: 18px;
    }
    .line {
      padding-inline: var(--s5);
    }
  }
</style>

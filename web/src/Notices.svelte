<script lang="ts">
  // What holds for a while and ends by itself: closed days, a delay. It goes
  // into every answer it matters to, and stands on the page where customers ask.
  import { data, day, daysTo, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, type Notice } from "./api.ts";
  import Spell from "./Spell.svelte";

  const list = data(() => api.listNotices(), ["notice"]);
  const doing = new Doing();
  let open = $state(false), id = $state(0), text = $state(""), starts = $state(""), ends = $state("");
  function edit(n?: Notice) {
    [id, text, starts, ends] = [n?.id ?? 0, n?.text ?? "", n?.starts ?? "", n?.ends ?? ""];
    doing.fault = undefined;
    open = true;
  }
  const save = () =>
    doing.do(async () => {
      await api.changeNotice({ notice: id || undefined, text: text.trim(), starts: starts || undefined, ends: ends || undefined });
      open = false;
      tell(t("Gut, das sage ich allen, die es angeht.", "Good, I tell everyone it matters to."), { undo: true });
      await list.again();
    }, true);
  const end = (n: Notice) => doing.do(async () => (await api.endNotice({ notice: n.id }), (open = false), tell(t("Gilt nicht mehr.", "It no longer holds."), { undo: true }), await list.again()));
  const span = (n: Notice) => (daysTo(n.starts) > 0 ? (n.ends && n.ends !== n.starts ? t(`${day(n.starts)} bis ${day(n.ends)}`, `${day(n.starts)} to ${day(n.ends)}`) : t(`Ab ${day(n.starts)}`, `From ${day(n.starts)}`)) : n.ends ? t(`Bis ${day(n.ends)}`, `Until ${day(n.ends)}`) : t("Bis du es beendest", "Until you end it"));
</script>

<section class="card">
  <h2 class="ct"><Icon name="clock" />{t("Gilt gerade", "True right now")}<button class="b sm end" onclick={() => edit()}><Icon name="plus" size={14} />{t("Hinweis", "Notice")}</button></h2>
  {#if list.value?.notices.length}
    <ul class="rows">
      {#each list.value.notices as n (n.id)}
        <li class="row"><button class="mid" onclick={() => edit(n)}><span>{n.text}</span><small class="mute">{span(n)}</small></button><button class="b sm" disabled={doing.now} onclick={() => end(n)}>{t("Beenden", "End it")}</button></li>
      {/each}
    </ul>
  {:else if list.fault}<Fault fault={list.fault} again={list.again} small />
  {:else}<p class="t2">{t("Urlaub, eine Verzögerung, etwas ist kaputt? Ein Satz genügt. Ich sage es jedem, den es betrifft, und höre von selbst damit auf.", "Holidays, a delay, something broken? One sentence is enough. I tell everyone it concerns, and stop by myself.")}</p>{/if}
</section>

{#if open}
  <Sheet title={id ? t("Hinweis ändern", "Change the notice") : t("Was sollen Kunden gerade wissen?", "What should customers know right now?")} onclose={() => (open = false)}>
    <form id="notice" class="form" onsubmit={(e) => (e.preventDefault(), void save())}>
      <!-- svelte-ignore a11y_autofocus -->
      <label class="field"><span>{t("So lesen es Kunden", "As customers read it")}</span><textarea autofocus bind:value={text} placeholder={t("Vom 24. Dezember bis 2. Januar haben wir zu. Bestellungen gehen ab dem 3. Januar raus.", "We are closed from 24 December to 2 January. Orders leave from 3 January on.")}></textarea></label>
      <div class="fix"><Spell {text} change={(x) => (text = x)} /></div>
      <div class="two">
        <label class="field"><span>{t("Ab (leer: sofort)", "From (empty: now)")}</span><input type="date" bind:value={starts} /></label>
        <label class="field"><span>{t("Bis einschließlich", "Until and including")}</span><input type="date" bind:value={ends} min={starts} /></label>
      </div>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </form>
    {#snippet foot()}<button class="b p l" form="notice" disabled={!text.trim() || doing.now}>{t("So sagen", "Tell them")}</button><button class="b l" onclick={() => (open = false)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .fix {
    margin-top: -8px;
  }
  .fix:empty {
    display: none;
  }
  section {
    container: notices / inline-size;
  }
  @container notices (max-width: 340px) {
    .rows .row {
      flex-wrap: wrap;
    }
    .rows .mid {
      flex-basis: 100%;
    }
  }
  .ct .end {
    margin-left: auto;
  }
  .row .mid {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    line-height: 1.45;
    text-align: left;
    cursor: pointer;
  }
  small {
    display: block;
    font-size: var(--t-cap);
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
    gap: 12px;
  }
</style>

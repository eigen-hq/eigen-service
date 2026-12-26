<script lang="ts">
  // What holds for a while and ends by itself: closed days, a delay. It goes
  // into every answer it matters to, and stands on the page where customers ask.
  import { data, day, daysTo, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, type Notice } from "./api.ts";
  import Holds from "./Holds.svelte";

  const list = data(() => api.listNotices(), ["notice"]);
  const doing = new Doing();
  let open = $state.raw<Partial<Notice>>(); // the one that lies open, or a new one
  const end = (n: Notice) => doing.do(async () => (await api.endNotice({ notice: n.id }), tell(t("Gilt nicht mehr.", "It no longer holds."), { undo: true }), await list.again()));
  const span = (n: Notice) => (daysTo(n.starts) > 0 ? (n.ends && n.ends !== n.starts ? t(`${day(n.starts)} bis ${day(n.ends)}`, `${day(n.starts)} to ${day(n.ends)}`) : t(`Ab ${day(n.starts)}`, `From ${day(n.starts)}`)) : n.ends ? t(`Bis ${day(n.ends)}`, `Until ${day(n.ends)}`) : t("Bis du es beendest", "Until you end it"));
</script>

<section class="card">
  <h2 class="ct"><Icon name="clock" />{t("Gilt gerade", "True right now")}<button class="b sm end" onclick={() => (open = {})}><Icon name="plus" size={14} />{t("Hinweis", "Notice")}</button></h2>
  {#if list.value?.notices.length}
    <ul class="rows">
      {#each list.value.notices as n (n.id)}
        <li class="row"><button class="mid" onclick={() => (open = n)}><span>{n.text}</span><small class="mute">{span(n)}</small></button><button class="b sm" disabled={doing.now} onclick={() => end(n)}>{t("Beenden", "End it")}</button></li>
      {/each}
    </ul>
  {:else if list.fault}<Fault fault={list.fault} again={list.again} small />
  {:else}<p class="t2">{t("Urlaub, eine Verzögerung, etwas ist kaputt? Ein Satz genügt. Ich sage es jedem, den es betrifft, und höre von selbst damit auf.", "Holidays, a delay, something broken? One sentence is enough. I tell everyone it concerns, and stop by myself.")}</p>{/if}
</section>

{#if open}<Holds n={open} again={list.again} onclose={() => (open = undefined)} />{/if}

<style>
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
</style>

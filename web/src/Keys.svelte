<script lang="ts">
  // What each key does, and the switch for whoever is better off without single letters.
  import { t } from "@cell/app";
  import { keys, mac } from "./keys.svelte.ts";
  const ctrl = mac ? "⌘" : t("Strg", "Ctrl");
  const all: [string[], string, boolean?][] = [
    [[ctrl, "↵"], t("Ja zu dem, was offen liegt: senden, merken, erledigt", "Yes to what lies open: send, keep, done")],
    [[ctrl, "Z"], t("Den letzten Schritt zurücknehmen", "Take back the last step")],
    [["J", "K"], t("Zum Nächsten und zurück", "To the next one and back"), true],
    [["↑", "↓"], t("Dasselbe, wenn du in der Liste bist", "The same, once you are in the list")],
    [["↵"], t("Öffnen", "Open")],
    [[ctrl, "K"], t("Mich etwas fragen oder jemanden suchen", "Ask me something or find someone")],
    [["?"], t("Diese Übersicht", "This overview"), true],
  ];
</script>

<dl>
  {#each all as [k, what, single] (what)}<div class:off={single && !keys.on}><dt>{#each k as x (x)}<kbd class="kbd">{x}</kbd>{/each}</dt><dd>{what}</dd></div>{/each}
</dl>
<div class="switch">
  <div><p class="b1" id="single">{t("Einzelne Buchstaben", "Single letters")}</p><p class="small t2">{t("J, K und ? wirken nur, wenn du gerade nicht schreibst. Wenn du dem Computer diktierst, schalte sie besser aus.", "J, K and ? work only while you are not writing. If you dictate to your computer, better switch them off.")}</p></div>
  <button type="button" class="sw" role="switch" aria-checked={keys.on} aria-labelledby="single" onclick={() => (keys.on = !keys.on)}></button>
</div>

<style>
  dl {
    display: grid;
    gap: 4px;
    margin: 0;
  }
  dl div {
    display: grid;
    grid-template-columns: 104px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    min-height: 36px;
  }
  dt {
    display: flex;
    gap: 4px;
  }
  dd {
    margin: 0;
    line-height: 1.4;
  }
  .kbd {
    min-width: 26px;
    padding: 6px 7px;
    color: var(--ink);
    font-size: var(--t-cap);
    text-align: center;
  }
  .off {
    color: var(--mute);
    text-decoration: line-through;
  }
  .switch {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .b1 {
    font-weight: 500;
  }
  .sw {
    flex: none;
  }
</style>

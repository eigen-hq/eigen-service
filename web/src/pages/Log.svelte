<script lang="ts">
  import { t } from "@cell/app";
  import Log from "@cell/app/Log.svelte";
  import { live } from "../api.ts";
  let via = $state("");
  const from: [string, string][] = [["", t("Alles", "Everything")], ["auto", t("Von mir aus", "By myself")], ["page", t("Von Menschen", "By people")]];
</script>

<div class="page">
  <header class="head"><h1 class="headline long">{t("Alles, was hier getan wurde", "Everything that was done here")}</h1><p class="lead">{t("Wer es war, ich oder ein Mensch, und der Weg zurück.", "Who it was, me or a person, and the way back.")}</p></header>
  <div class="seg" role="radiogroup" aria-label={t("Von wem", "By whom")}>{#each from as [v, l] (v)}<button role="radio" aria-checked={via === v} onclick={() => (via = v)}>{l}</button>{/each}</div>
  <section class="card">{#key via}<Log {via} tables={live} />{/key}</section>
</div>

<style>
  .seg {
    justify-self: start;
  }
</style>

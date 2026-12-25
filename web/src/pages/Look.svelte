<script lang="ts">
  import { t } from "@cell/app";
  import Install from "@cell/app/Install.svelte";
  import Look from "@cell/app/Look.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Keys from "../Keys.svelte";
</script>

<div class="page">
  <header class="head"><h1 class="headline long">{t("So sieht es für dich aus", "How it looks to you")}</h1><p class="lead">{t("Gilt nur für dich, in diesem Browser.", "Only for you, in this browser.")}</p></header>
  <section class="card"><Look /></section>
  <section class="card keys"><h2 class="ct"><Icon name="sliders" />{t("Mit der Tastatur", "By keyboard")}</h2><Keys /></section>
  <Install />
</div>

<style>
  /* Whoever has no keyboard needs none of it. */
  @media (hover: none) and (pointer: coarse) {
    .keys {
      display: none;
    }
  }
</style>

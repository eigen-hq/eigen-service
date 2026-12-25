<script lang="ts">
  // The company's website, read once it is named: most of what customers ask stands there.
  import { data, Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "./api.ts";
  let { again, bare = false }: { again: () => Promise<void>; /** Without the line on what it is read for. */ bare?: boolean } = $props();
  const house = data(() => api.getHouse(), ["house"]);
  let site = $state(""), read = $state(false);
  const host = $derived((house.value?.website || site).replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, ""));
  const doing = new Doing();
  const look = () =>
    doing.do(async () => {
      await api.readWebsite({ url: site.trim() });
      read = true;
      await again();
    }, true);
</script>

{#if read || house.value?.website}<p class="t2 ok"><Icon name="check" size={16} /><span>{t(`Bei ${host} lese ich nach. Was ich dort finde, steht unter`, `I look things up at ${host}. What I find there stands under`)} <a class="lk" href="/topics">{t("Themen", "Topics")}</a>.</span></p>
{:else}
  {#if !bare}<p class="t2">{t("Dort lese ich Preise, Öffnungszeiten und Versand nach, damit ich nichts erfinde.", "There I look up prices, opening hours and shipping, so I never make anything up.")}</p>{/if}
  <form onsubmit={(e) => (e.preventDefault(), site.trim() && void look())}><input class="in" bind:value={site} inputmode="url" placeholder="example.com" aria-label={t("Adresse der Website", "The website's address")} /><button class="b l" disabled={!site.trim() || doing.now}>{t("Lies sie", "Read it")}</button></form>
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
{/if}

<style>
  .t2 {
    max-width: 64ch;
    line-height: 1.5;
  }
  form {
    display: flex;
    gap: 8px;
    max-width: 520px;
  }
  form .in,
  form .b {
    height: 44px;
  }
  .ok {
    display: flex;
    align-items: center;
    gap: 8px;
  }
</style>

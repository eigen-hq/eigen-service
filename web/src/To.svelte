<script lang="ts">
  // Whom an answer goes to, at the head of it as in any mail. Whoever says yes reads this first.
  import { first, t } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Checked } from "./api.ts";

  let { check, name = "", only = false, flip }: { check?: Checked; name?: string; /** Without those who were copied in. */ only?: boolean; flip?: () => void } = $props();
  const copies = $derived(check?.copies ?? []);
</script>

{#if check?.to || copies.length}
  <ul>
    {#if check?.to}
      <li class:new={check.was}><Icon name={check.was ? "warn" : "mail"} size={14} /><span>{#if check.was}{t("An die neue Adresse", "To the new address")} <b>{check.to}</b>{t(`, bisher ${check.was}`, `, so far ${check.was}`)}{:else}{t("An", "To")} {check.to}{/if}{#if check.typed}<span class="t2">{check.typed === "page" ? t(", auf eurer Seite eingetippt und nicht bestätigt. Wer das war, liest die Antwort dort mit", ", typed on your page and not confirmed. Whoever did that reads the answer there") : t(", in ein Formular eingetippt und nicht bestätigt", ", typed into a form and not confirmed")}</span>{/if}</span></li>
    {/if}
    {#if copies.length}
      <li><Icon name="team" size={14} /><span>{only ? t(`Nur an ${first(name)}`, `Only to ${first(name)}`) : t(`Kopie an ${copies.map((c) => c.name || c.address).join(", ")}`, `Copy to ${copies.map((c) => c.name || c.address).join(", ")}`)}</span>{#if flip}<button type="button" class="lk" onclick={flip}>{only ? t("Doch mit Kopie", "With the copy after all") : t(`Nur an ${first(name)}`, `Only to ${first(name)}`)}</button>{/if}</li>
    {/if}
  </ul>
{/if}

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 20px;
    padding: 10px 18px;
    border-bottom: 1px solid var(--hl);
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    max-width: 100%;
    min-height: 24px;
    overflow-wrap: anywhere;
  }
  li > :global(svg) {
    flex: none;
    color: var(--mute);
  }
  .lk {
    color: var(--ink);
    text-decoration: underline;
    text-decoration-color: var(--mute);
    text-underline-offset: 3px;
  }
  .new {
    padding: 4px 14px 4px 12px;
    margin-left: -6px;
    border-radius: 16px;
    background: color-mix(in oklch, var(--warn) 22%, transparent);
  }
  .new > :global(svg) {
    color: inherit;
  }
  @media (max-width: 720px) {
    ul {
      padding: 10px 14px;
    }
  }
</style>

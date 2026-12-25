<script lang="ts">
  // Where an answer goes and what it carries. Whoever says yes reads this first.
  import { first, t, view } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Checked } from "./api.ts";
  type File = { id: number; name: string; mime?: string };

  let { check, name = "", files, drop, only = false, flip }: { check?: Checked; name?: string; /** What goes along; else what the check found. */ files?: File[]; drop?: (i: number) => void; /** Without those who were copied in. */ only?: boolean; flip?: () => void } = $props();
  const along = $derived(files ?? check?.files ?? []), copies = $derived(check?.copies ?? []);
</script>

{#if check?.to || along.length || copies.length}
  <ul>
    {#if check?.to}
      <li class:new={check.was}><Icon name={check.was ? "warn" : "mail"} size={14} /><span>{#if check.was}{t("An die neue Adresse", "To the new address")} <b>{check.to}</b>{t(`, bisher ${check.was}`, `, so far ${check.was}`)}{:else}{t("An", "To")} {check.to}{/if}{#if check.typed}<span class="t2">{t(", auf eurer Seite eingetippt und nicht bestätigt", ", typed on your page and not confirmed")}</span>{/if}</span></li>
    {/if}
    {#each along as f, i (f.id)}<li><Icon name="clip" size={14} />{#if f.mime}<button type="button" class="lk cut" onclick={() => view({ ...f, mime: f.mime! })}>{f.name}</button>{:else}<span class="cut">{f.name}</span>{/if}{#if drop}<button type="button" aria-label={t(`${f.name} weglassen`, `Leave out ${f.name}`)} onclick={() => drop(i)}><Icon name="x" size={12} /></button>{/if}</li>{/each}
    {#if copies.length}
      <li class:off={only}><Icon name="team" size={14} /><span>{only ? t(`Nur an ${first(name)}`, `Only to ${first(name)}`) : t(`Kopie an ${copies.map((c) => c.name || c.address).join(", ")}`, `Copy to ${copies.map((c) => c.name || c.address).join(", ")}`)}</span>{#if flip}<button type="button" class="lk" onclick={flip}>{only ? t("Doch mit Kopie", "With the copy after all") : t(`Nur an ${first(name)}`, `Only to ${first(name)}`)}</button>{/if}</li>
    {/if}
  </ul>
{/if}

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    padding: 0 18px 14px;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    max-width: 100%;
    min-height: 32px;
    padding: 4px 14px 4px 12px;
    border-radius: 16px;
    background: var(--tint2);
    overflow-wrap: anywhere;
  }
  li:has(> button) {
    padding-right: 6px;
  }
  .lk {
    color: var(--ink);
    text-decoration: underline;
    text-decoration-color: var(--mute);
    text-underline-offset: 3px;
  }
  li:has(> .lk:last-child) {
    padding-right: 14px;
  }
  li > :global(svg) {
    flex: none;
  }
  li > button:not(.lk) {
    display: grid;
    flex: none;
    place-items: center;
    width: 24px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: inherit;
  }
  .new {
    background: color-mix(in oklch, var(--warn) 22%, transparent);
  }
  @media (max-width: 720px) {
    ul {
      padding: 0 14px 12px;
    }
  }
</style>

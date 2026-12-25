<script lang="ts">
  // Puts files beside the words, and shows which ones are there.
  import { t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Files } from "./files.svelte.ts";
  let { files, list = false }: { files: Files; /** The files themselves; else the button for more. */ list?: boolean } = $props();
  let field = $state<HTMLInputElement>();
</script>

<svelte:window ononline={() => !list && void files.again()} />
{#if list}
  {#if files.list.length}
    <ul>
      {#each files.list as f, i (f)}
        <li class:bad={f.fault} aria-busy={!f.key && !f.fault}>
          <Icon name={f.fault ? "warn" : "clip"} size={14} /><span class="n">{f.name}{#if f.fault}<small>{f.fault}</small>{/if}</span>
          {#if f.again}<button type="button" class="re" onclick={files.again}>{t("Noch einmal", "Try again")}</button>{/if}
          <button type="button" aria-label={t(`${f.name} weglassen`, `Leave out ${f.name}`)} onclick={() => files.drop(i)}><Icon name="x" size={12} /></button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if files.over}<p class="small t2 over">{files.over === 1 ? t("Eine Datei passte nicht mehr dazu: Fünf gehen auf einmal. Schick sie danach hinterher.", "One file did not fit: five go at once. Send it right after.") : t(`${files.over} Dateien passten nicht mehr dazu: Fünf gehen auf einmal. Schick sie danach hinterher.`, `${files.over} files did not fit: five go at once. Send them right after.`)}</p>{/if}
{:else}
  <span class="sr" role="status">{files.said}</span>
  <button type="button" class="b l round" aria-label={t("Foto oder Datei anhängen", "Attach a photo or a file")} title={t("Foto oder Datei anhängen", "Attach a photo or a file")} disabled={files.list.length >= 5} onclick={() => field?.click()}><Icon name="clip" size={18} /></button>
  <input type="file" multiple hidden accept="image/*,video/*,application/pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.odt,.ods" bind:this={field} onchange={(e) => (void files.add(e.currentTarget.files), (e.currentTarget.value = ""))} />
{/if}

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  li {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    max-width: 100%;
    min-height: 36px;
    padding: 6px 6px 6px 12px;
    border-radius: 18px;
    background: var(--field);
    font-size: var(--t-sm);
    overflow: hidden;
  }
  li[aria-busy="true"]::after {
    content: "";
    position: absolute;
    inset: auto 0 0;
    height: 2px;
    background: var(--vizg, var(--grad));
    animation: run 1.1s var(--ease) infinite;
  }
  @keyframes run {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(100%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    li[aria-busy="true"]::after {
      animation: none;
      opacity: 0.6;
    }
  }
  .n {
    min-width: 0;
    overflow-wrap: anywhere;
    line-height: 1.35;
  }
  small {
    display: block;
    color: var(--t2);
  }
  .bad {
    color: var(--bad-ink);
  }
  .b.l.round {
    width: var(--h-l);
    padding: 0;
  }
  li button {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    display: grid;
    place-items: center;
    flex: none;
    width: 28px;
    height: 28px;
    border-radius: 50%;
  }
  li .re {
    width: auto;
    padding: 0 10px;
    border-radius: 14px;
    box-shadow: inset 0 0 0 1px currentColor;
    font-size: var(--t-cap);
    font-weight: 600;
    white-space: nowrap;
  }
  .over {
    margin-top: 6px;
    line-height: 1.45;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  li button:hover {
    background: var(--tint2);
  }
</style>

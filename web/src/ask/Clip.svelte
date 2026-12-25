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
        {@const on = !f.key && !f.fault}
        <li class:bad={f.fault && !f.again} class:pic={f.look} aria-busy={on} style:--p={f.part}>
          {#if f.look}<img src={f.look} alt="" />{:else}<span class="i"><Icon name={f.fault && !f.again ? "warn" : "clip"} size={14} /></span>{/if}
          <span class="n">{f.name}{#if f.fault}<small>{f.fault}</small>{:else if on}<small>{f.part ? t(`Lädt hoch, ${Math.floor(100 * f.part)} %`, `Uploading, ${Math.floor(100 * f.part)} %`) : t("Lädt hoch", "Uploading")}</small>{/if}</span>
          {#if f.again}<button type="button" aria-label={t(`${f.name} noch einmal hochladen`, `Upload ${f.name} once more`)} onclick={files.again}><Icon name="reset" size={14} /></button>{/if}
          <button type="button" aria-label={t(`${f.name} weglassen`, `Leave out ${f.name}`)} onclick={() => files.drop(i)}><Icon name="x" size={12} /></button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if files.over}<p class="small t2 over">{files.over === 1 ? t("Eine Datei passte nicht mehr dazu: Fünf gehen auf einmal, weitere danach.", "One file did not fit: five go at once. Send it right after.") : t(`${files.over} Dateien passten nicht mehr dazu: Fünf gehen auf einmal, weitere danach.`, `${files.over} files did not fit: five go at once. Send them right after.`)}</p>{/if}
{:else}
  <span class="sr" role="status">{files.said}</span>
  <button type="button" class="b l round" aria-label={t("Foto oder Datei anhängen", "Attach a photo or a file")} title={t("Foto oder Datei anhängen", "Attach a photo or a file")} disabled={files.list.length >= 5} onclick={() => field?.click()}><Icon name="clip" size={18} /></button>
  <input type="file" multiple hidden accept="image/*,video/*,application/pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.odt,.ods" bind:this={field} onchange={(e) => (files.add(e.currentTarget.files), (e.currentTarget.value = ""))} />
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
    min-height: 44px;
    padding: 6px;
    border-radius: 14px;
    background: var(--field);
    font-size: var(--t-sm);
    overflow: hidden;
  }
  img {
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 9px;
    object-fit: cover;
  }
  .i {
    margin-left: 8px;
  }
  li[aria-busy="true"]::after {
    content: "";
    position: absolute;
    inset: auto 0 0;
    height: 3px;
    background: var(--vizg, var(--grad));
    transform: scaleX(max(0.04, var(--p)));
    transform-origin: left;
    transition: transform var(--d2) var(--ease);
  }
  li[aria-busy="true"] img {
    opacity: 0.65;
  }
  @media (prefers-reduced-motion: reduce) {
    li[aria-busy="true"]::after {
      transition: none;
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
    font-variant-numeric: tabular-nums;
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
    width: 32px;
    height: 32px;
    border-radius: 50%;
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
